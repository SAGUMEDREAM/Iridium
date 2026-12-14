// Package axnotice signals a denied macOS Accessibility operation on the machine
// running the command. Only the notification name crosses process boundaries.
package axnotice

import (
	"os"
	"strconv"
	"sync"
	"time"

	"github.com/ebitengine/purego"
)

var name = "user.uid." + strconv.Itoa(os.Getuid()) + ".ltd.kumo.iridium.accessibility.denied"

var post = sync.OnceValue(func() func(string) uint32 {
	var f func(string) uint32
	purego.RegisterLibFunc(&f, purego.RTLD_DEFAULT, "notify_post")
	return f
})

func signal() { post()(name) }

// Listen subscribes to the local service and the app's own executors. Darwin
// coalesces repeated posts. Its first check is always true, even on a fresh install.
func Listen(onDenied func()) func() {
	var register func(string, *int32) uint32
	var check func(int32, *int32) uint32
	var cancel func(int32) uint32
	purego.RegisterLibFunc(&register, purego.RTLD_DEFAULT, "notify_register_check")
	purego.RegisterLibFunc(&check, purego.RTLD_DEFAULT, "notify_check")
	purego.RegisterLibFunc(&cancel, purego.RTLD_DEFAULT, "notify_cancel")
	var token, changed int32
	if register(name, &token) != 0 {
		return func() {}
	}
	check(token, &changed)
	stop := make(chan struct{})
	go func() {
		defer cancel(token)
		t := time.NewTicker(time.Second)
		defer t.Stop()
		for {
			select {
			case <-stop:
				return
			case <-t.C:
				if check(token, &changed) == 0 && changed != 0 {
					onDenied()
				}
			}
		}
	}()
	return func() { close(stop) }
}
