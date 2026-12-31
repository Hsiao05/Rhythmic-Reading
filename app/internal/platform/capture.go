package platform

// CaptureResult holds the outcome of capturing the user's current text selection.
type CaptureResult struct {
	Text             string
	HTML             string
	Fresh            bool
	NeedsPermission  bool
	PermissionPrompt string
}
