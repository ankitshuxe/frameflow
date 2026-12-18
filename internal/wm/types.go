package wm

// WindowInfo describes a currently visible, manageable window for the Settings UI.
type WindowInfo struct {
	HWND     uintptr `json:"hwnd"`
	Title    string  `json:"title"`
	Process  string  `json:"process"`
	Tiled    bool    `json:"tiled"`
	Floating bool    `json:"floating"`
}
