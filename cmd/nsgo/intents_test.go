package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	projectcfg "github.com/nsgo-dev/nsgo/project"
)

// intentsProject has an intent that opens the app with a text, one that the app answers, and catalogs for the texts of the first.
func intentsProject(t *testing.T) *project {
	t.Helper()
	dir := t.TempDir()
	locales := filepath.Join(dir, "locales")
	writeFiles(t, locales, map[string]string{
		"en.yaml": "start: Start a task\nstartText: What should be done?\nstartPhrase: Start a task in {app}\n",
		"ja.yaml": "start: タスクを開始\nstartPhrase: \"{app}でタスクを開始\"\n",
	})
	p := &project{Dir: dir, Name: "Example", ID: "dev.example.app", Version: "1.0.0", Intents: []projectcfg.Intent{
		{ID: "start", Title: "start", Icon: "plus", Phrases: []string{"startPhrase", "New \"task\" in {app}"}, Link: "example://start?text={text}", Parameters: []projectcfg.IntentParameter{{Name: "text", Title: "startText"}}},
		{ID: "what-is-waiting", Title: "What is waiting", Description: "Says what waits for you.", Unlocked: true},
	}}
	p.I18n.Dir, p.I18n.Source = locales, "en"
	return p
}

func TestIntentsSwift(t *testing.T) {
	p := intentsProject(t)
	src, err := intentsSwift(p)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`static var title: LocalizedStringResource = "start"`,
		`@Parameter(title: "startText", requestValueDialog: "startText") var p_text: String`,
		`try openIntentLink("example://start?text={text}", ["text": p_text])`,
		`try await answerIntent("what-is-waiting", [:])`,
		`static var authenticationPolicy: IntentAuthenticationPolicy = .requiresAuthentication`,
		`static var description = IntentDescription("Says what waits for you.")`,
		`AppShortcut(intent: NSGoAppIntent_start(), phrases: ["Start a task in \(.applicationName)", "New \"task\" in \(.applicationName)"], shortTitle: "start", systemImageName: "plus")`,
	} {
		if !strings.Contains(src, want) {
			t.Errorf("no %s in\n%s", want, src)
		}
	}
	if strings.Count(src, "AppShortcut(") != 1 {
		t.Errorf("an intent without phrases is an App Shortcut:\n%s", src)
	}
	for _, phrase := range []string{"start", "unknown", "startNothing: Say it", "startTwice: \"{app} {app}\"", "startOther: \"{app} {name}\""} {
		key, _, isNew := strings.Cut(phrase, ":")
		if isNew {
			writeFiles(t, p.I18n.Dir, map[string]string{"en.yaml": phrase + "\n"})
		}
		p.Intents[0].Phrases = []string{key}
		if _, err := intentsSwift(p); err == nil {
			t.Errorf("takes the phrase %q", phrase)
		}
	}
}

// TestShortcutIntents checks that nsgo.yaml's shortcuts are one App Shortcut, which an app without them lacks.
func TestShortcutIntents(t *testing.T) {
	p := intentsProject(t)
	if src, err := intentsSwift(p); err != nil || strings.Contains(src, "NSGoOpenShortcut") {
		t.Errorf("an app without shortcuts has their intent: %v", err)
	}
	p.Intents = nil
	if p.hasIntents() || p.intentsPlist() != "" {
		t.Error("an app without intents and shortcuts has App Intents")
	}
	p.Shortcuts = []projectcfg.Shortcut{{ID: "new", Title: `New "note"`, Icon: "plus", Link: "https://example.dev/new"}, {ID: "find", Title: "Find", Subtitle: "Any note", Link: "example://find"}}
	src, err := intentsSwift(p)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`NSGoShortcut(id: "new", title: "New \"note\"", subtitle: "", icon: "plus", link: "https://example.dev/new")`,
		`NSGoShortcut(id: "find", title: "Find", subtitle: "Any note", icon: "", link: "example://find")`,
		`AppShortcut(intent: NSGoOpenShortcut(), phrases: ["\(\.$shortcut) \(.applicationName)", `,
	} {
		if !strings.Contains(src, want) {
			t.Errorf("no %s in\n%s", want, src)
		}
	}
	if !strings.Contains(p.intentsPlist(), intentsKey) {
		t.Error("the app does not load its intents")
	}
	writeFiles(t, p.I18n.Dir, map[string]string{"fr.yaml": "start: Commencer\n", "zh-TW.yaml": "start: 開始\n"})
	app := t.TempDir()
	if err := p.writeIntentLocalizations(app); err != nil {
		t.Fatal(err)
	}
	for file, want := range map[string]string{
		"en.lproj/AppShortcuts.strings":    `"${shortcut} in ${applicationName}" = "${shortcut} in ${applicationName}";`,
		"fr.lproj/AppShortcuts.strings":    `"${shortcut} in ${applicationName}" = "${shortcut} ${applicationName}";`,
		"ja.lproj/AppShortcuts.strings":    `"${shortcut} in ${applicationName}" = "${applicationName}で${shortcut}";`,
		"ja.lproj/Localizable.strings":     `"Open Quick Action" = "クイックアクションを開く";`,
		"zh-TW.lproj/Localizable.strings":  `"Quick Action" = "快速動作";`,
		"zh-TW.lproj/AppShortcuts.strings": `"${applicationName} ${shortcut}" = "${applicationName} ${shortcut}";`,
	} {
		if got, err := os.ReadFile(filepath.Join(app, filepath.FromSlash(file))); err != nil || !strings.Contains(string(got), want) {
			t.Errorf("%s = %q, %v, want %s", file, got, err, want)
		}
	}
	clip := *p
	clip.AppClip = &projectcfg.AppClip{Name: "Clip", ID: "dev.example.app.Clip"}
	if clip.clipProject().hasIntents() || macTestProject(p, true).hasIntents() {
		t.Error("an App Clip or a test's host has the intents of shortcuts")
	}
}

// TestShortcutsWithoutXcode checks that an app whose shortcuts alone want App Intents builds where Xcode's tools are missing, and one with intents fails.
func TestShortcutsWithoutXcode(t *testing.T) {
	ctx := context.WithValue(t.Context(), processRunnerKey{}, processRunner(func(context.Context, processCommand) ([]byte, error) { return nil, errors.New("no Xcode") }))
	p, app := intentsProject(t), t.TempDir()
	if addMacWidgets(ctx, p, app, "arm64") == nil || addIOSWidgets(ctx, p, app, true) == nil {
		t.Error("the intents were left out without an error")
	}
	p.Intents, p.Shortcuts = nil, []projectcfg.Shortcut{{ID: "new", Title: "New", Link: "example://new"}}
	for _, add := range []func() error{
		func() error { return addMacWidgets(ctx, p, app, "arm64") }, func() error { return addMacIntents(ctx, p, app) },
		func() error { return addIOSWidgets(ctx, p, app, true) }, func() error { return addIOSIntents(ctx, p, app) },
	} {
		if err := add(); err != nil {
			t.Error(err)
		}
	}
}

func TestIntentLocalizations(t *testing.T) {
	p, app := intentsProject(t), t.TempDir()
	if err := p.writeIntentLocalizations(app); err != nil {
		t.Fatal(err)
	}
	for file, want := range map[string]string{
		"en.lproj/Localizable.strings":  "\"start\" = \"Start a task\";\n\"startText\" = \"What should be done?\";\n",
		"ja.lproj/Localizable.strings":  "\"start\" = \"タスクを開始\";\n\"startText\" = \"What should be done?\";\n",
		"en.lproj/AppShortcuts.strings": "\"Start a task in ${applicationName}\" = \"Start a task in ${applicationName}\";\n",
		"ja.lproj/AppShortcuts.strings": "\"Start a task in ${applicationName}\" = \"${applicationName}でタスクを開始\";\n",
	} {
		if got, err := os.ReadFile(filepath.Join(app, filepath.FromSlash(file))); err != nil || string(got) != want {
			t.Errorf("%s = %q, %v, want %q", file, got, err, want)
		}
	}
}

// TestIntentsCompile compiles the library of an app with intents and no widgets, whose metadata names the intents and the phrases.
func TestIntentsCompile(t *testing.T) {
	if runtime.GOOS != "darwin" || exec.Command("xcrun", "--sdk", "iphonesimulator", "--find", "swiftc").Run() != nil {
		t.Skip("needs Xcode")
	}
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	t.Setenv("HOME", t.TempDir()) // os.UserCacheDir reads it on macOS
	p := intentsProject(t)
	p.Shortcuts = []projectcfg.Shortcut{{ID: "new", Title: "New note", Icon: "plus", Link: "example://new"}}
	w, err := compileWidgets(t.Context(), p, iosWidgetTarget(true))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(w.exe); err == nil {
		t.Error("an app with intents alone has a widget extension")
	}
	out, err := exec.Command("nm", "-gU", w.lib).Output()
	for _, sym := range []string{"_nsgo_intent_listen", "_nsgo_intent_answer", "_nsgo_intent_links", "_nsgo_shortcuts_set"} {
		if err != nil || !strings.Contains(string(out), sym) {
			t.Errorf("the library exports no %s: %v", sym, err)
		}
	}
	info := encodePlist(map[string]any{"CFBundleIdentifier": p.ID, "CFBundleName": p.Name, "CFBundleDisplayName": p.Name, "CFBundleDevelopmentRegion": "en"})
	app := t.TempDir()
	if err := addIOSWidgets(t.Context(), p, app, true); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(app, "Info.plist"), info, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := addIOSIntents(t.Context(), p, app); err != nil {
		t.Fatal(err)
	}
	checkIntentsBundle(t, app)
	if _, err := os.Stat(iosWidgetsAppex(app)); err == nil {
		t.Error("the app got a widget extension")
	}

	mac := filepath.Join(t.TempDir(), "Example.app")
	if err := addMacWidgets(t.Context(), p, mac, runtime.GOARCH); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(mac, "Contents", "Info.plist"), info, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := addMacIntents(t.Context(), p, mac); err != nil {
		t.Fatal(err)
	}
	checkIntentsBundle(t, filepath.Join(mac, "Contents", "Resources"))
	if _, err := os.Stat(macWidgetsAppex(mac)); err == nil {
		t.Error("the macOS app got a widget extension")
	}
	if _, err := os.Stat(filepath.Join(mac, "Contents", "Frameworks", widgetKitDylib)); err != nil {
		t.Error(err)
	}
}

// checkIntentsBundle checks the metadata and Siri's phrases of intentsProject's intents and a shortcut in a bundle's resources.
func checkIntentsBundle(t *testing.T, resources string) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(resources, appIntentsMetadata, "extract.actionsdata"))
	for _, want := range []string{"NSGoAppIntent_start", "NSGoOpenShortcut", "${shortcut} in ${applicationName}", "NSGoAppIntent_what_his_hwaiting", "NSGoActionIntent", "Start a task in ${applicationName}"} {
		if err != nil || !strings.Contains(string(data), want) {
			t.Errorf("the app's metadata lacks %s: %v", want, err)
		}
	}
	entries, _ := os.ReadDir(filepath.Join(resources, appIntentsMetadata))
	if !slices.ContainsFunc(entries, func(e os.DirEntry) bool {
		return strings.Contains(e.Name(), "nlu") || strings.Contains(e.Name(), "ssu")
	}) {
		t.Errorf("no phrases were prepared for Siri: %v", entries)
	}
}
