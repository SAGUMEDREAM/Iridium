package desktop

// openIn shows address, at link ("": its page as it is, its first page if it has none yet), in
// the window used last (mainwin.go).
func (u *ui) openIn(address, link string) {
	go u.showServer(address, link)
}

// gone: address left the list, or was logged out of: its pages leave every window.
func (u *ui) gone(address string) { u.leave(address) }
