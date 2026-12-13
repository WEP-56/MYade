package app

import "context"

// The immutable grant, not the currently focused chat or a global setting,
// decides which worker may wait for this renderer. Other projects never wait.
func (p *projectDesign) WaitDesignTools(ctx context.Context, cwd string) (bool, error) {
	if !sameDesignPath(cwd, p.root) {
		return false, nil
	}
	if w, ok := p.source.(interface {
		WaitDesignTools(context.Context, string) error
	}); ok {
		return true, w.WaitDesignTools(ctx, cwd)
	}
	return true, nil
}
