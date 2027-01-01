//go:build darwin

package windowing

import (
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

type point struct{ X, Y float64 }

type rectangle struct{ Origin, Size point }

// draggableClassName names the subclass given to the web view of the window.
const draggableClassName = "SlophausWebView"

// DragFromBackground lets the title bar move the window while another
// application is in front, as native title bars do. macOS uses the click that
// activates a window for that alone unless the view under it asks for it, and
// a web view does not, so the page never saw the start of the drag. Only the
// title bar asks: a click elsewhere still just activates the window. It must
// run on the main thread, and does nothing the second time.
func DragFromBackground(window unsafe.Pointer, titleBarHeight float64) {
	if window == nil {
		return
	}
	webView := findWebView(objc.ID(uintptr(window)).Send(objc.RegisterName("contentView")))
	if webView == 0 || objc.GetClass(draggableClassName) != 0 {
		return
	}
	acceptsFirstMouse := objc.RegisterName("acceptsFirstMouse:")
	class, err := objc.RegisterClass(draggableClassName, webView.Class(), nil, nil, []objc.MethodDef{{
		Cmd: acceptsFirstMouse,
		Fn: func(self objc.ID, command objc.SEL, event objc.ID) bool {
			if event != 0 {
				location := objc.Send[point](event, objc.RegisterName("locationInWindow"))
				frame := objc.Send[rectangle](self.Send(objc.RegisterName("window")), objc.RegisterName("frame"))
				// Window coordinates start at the bottom.
				if location.Y > frame.Size.Y-titleBarHeight {
					return true
				}
			}
			return objc.SendSuper[bool](self, command, event)
		},
	}})
	if err != nil {
		return
	}
	var setClass func(object objc.ID, class objc.Class) objc.Class
	purego.RegisterLibFunc(&setClass, purego.RTLD_DEFAULT, "object_setClass")
	setClass(webView, class)
}

// findWebView returns the first web view at or under a view, or 0.
func findWebView(view objc.ID) objc.ID {
	if view == 0 {
		return 0
	}
	webViewClass := objc.GetClass("WKWebView")
	if objc.Send[bool](view, objc.RegisterName("isKindOfClass:"), webViewClass) {
		return view
	}
	children := view.Send(objc.RegisterName("subviews"))
	count := objc.Send[uint](children, objc.RegisterName("count"))
	for index := range count {
		if found := findWebView(children.Send(objc.RegisterName("objectAtIndex:"), index)); found != 0 {
			return found
		}
	}
	return 0
}
