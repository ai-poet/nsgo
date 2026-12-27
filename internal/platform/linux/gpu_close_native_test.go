//go:build linux && !android

package linux

import (
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/gpu"
	"github.com/nsgo-dev/nsgo/internal/driver"
)

// TestLinuxClosingAWindowFreesANestedGPUView closes an app whose second window shows a GPU view inside another view: what the view holds is freed while its GL context lives, not after, where epoxy ends the process for want of a context.
func TestLinuxClosingAWindowFreesANestedGPUView(t *testing.T) {
	if testing.Short() {
		t.Skip("opens a window")
	}
	mod := gpu.MustCompileWGSL(`
@vertex
fn vs_main(@builtin(vertex_index) idx: u32) -> @builtin(position) vec4<f32> {
	return vec4<f32>(f32(idx) - 1.0, f32(idx % 2u), 0.5, 1.0);
}

@fragment
fn fs_main() -> @location(0) vec4<f32> {
	return vec4<f32>(1.0, 0.0, 0.0, 1.0);
}
`)
	supported, drawn := make(chan bool, 1), make(chan struct{}, 1)
	title := "nsgo-close-gpu"
	w, closeWin := openTestWindow(t, func(cx *core.Scope) core.Node {
		cx.SetTitle(title)
		supported <- cx.Env().SupportsGPU()
		if cx.Env().SupportsGPU() {
			desktop.OpenWindow(cx, desktop.WindowOptions{Title: "GPU", Width: 200, Height: 200}, func(cx *core.Scope) core.Node {
				var pipe *gpu.Pipeline
				view := gpu.View(cx, gpu.ViewProps{
					Style:   core.Style{Width: driver.Pt(100), Height: driver.Pt(100)},
					OnError: func(err gpu.Error) { t.Errorf("gpu.View: %v", err) },
					OnReady: func(dev *gpu.Device) {
						var err error
						pipe, err = dev.CreatePipeline(cx, gpu.PipelineDesc{
							Vertex:    gpu.ShaderStage{Module: mod, EntryPoint: "vs_main"},
							Fragment:  gpu.ShaderStage{Module: mod, EntryPoint: "fs_main"},
							Primitive: gpu.PrimitiveState{Topology: gpu.TopologyTriangleList},
							Targets:   []gpu.ColorTargetState{{Format: dev.SurfaceFormat()}},
						})
						if err != nil {
							t.Errorf("CreatePipeline: %v", err)
						}
					},
					OnFrame: func(frame *gpu.Frame) {
						if pipe == nil {
							return
						}
						pass := frame.BeginRenderPass(gpu.RenderPassDesc{})
						pass.SetPipeline(pipe)
						pass.Draw(3, 0)
						pass.End()
						frame.Submit()
						frame.Device().ReadSurface(func([]byte, error) {
							select {
							case drawn <- struct{}{}:
							default:
							}
						})
					},
				})
				return core.View{Children: []core.Node{core.View{Children: []core.Node{view}}}}
			})
		}
		return core.View{}
	}, Options{Title: title, Width: 200, Height: 200})
	defer closeWin()
	if !<-supported {
		t.Skip("OpenGL 3.3 / ES 3.0 unavailable in this Linux environment")
	}
	select {
	case <-drawn:
	case <-time.After(10 * time.Second):
		t.Fatal("the second window's GPU view did not draw")
	}

	makeCurrent, live, dead := gtkGLAreaMakeCurrent, 0, 0
	w.onLoop(t, func() {
		bindWindowLimits()
		gtkGLAreaMakeCurrent = func(area uintptr) {
			if gtkWidgetGetRealized(area) == 0 {
				dead++
				return
			}
			live++
			makeCurrent(area)
		}
	})
	closeWin()
	gtkGLAreaMakeCurrent = makeCurrent
	if live == 0 || dead != 0 {
		t.Errorf("closing made the area's context current %d times and an area without one %d times; want at least once and never", live, dead)
	}
}
