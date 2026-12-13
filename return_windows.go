//go:build windows

package main

import (
	"strings"
	"time"
)

// When the power comes back, the laptop is busy by itself for a while: the
// NVIDIA card wakes up, Lenovo switches its own profile for the charger,
// Windows changes the power source. Putting everything back in that same
// second made the video driver fall over (0x113 in NvDispatchPower). So the
// settings come back one by one, after the laptop has settled.

const (
	settleAfterPower = 40 * time.Second // quiet time after the charger appeared
	returnGap        = 6 * time.Second  // between two steps
)

type returnStep struct {
	name string
	run  func()
}

// planReturn queues the steps and starts them when the laptop has settled.
func (a *app) planReturn(steps []returnStep) {
	a.finishReturn() // a return still going: finish it first
	if len(steps) == 0 {
		return
	}
	start := time.Now().Add(2 * time.Second)
	if quiet := a.acSince.Add(settleAfterPower); !a.acSince.IsZero() && quiet.After(start) {
		start = quiet
	}
	a.retSteps = steps
	a.retGen++
	gen := a.retGen
	a.log("return planned: %d steps from %s", len(steps), start.Format("15:04:05"))
	go func() {
		time.Sleep(time.Until(start))
		for {
			done := make(chan bool, 1)
			a.post(func() { done <- a.returnNext(gen) })
			if !<-done {
				return
			}
			time.Sleep(returnGap)
		}
	}()
}

// returnNext runs one step and says whether more are left.
func (a *app) returnNext(gen int) bool {
	if gen != a.retGen || len(a.retSteps) == 0 {
		return false
	}
	s := a.retSteps[0]
	a.retSteps = a.retSteps[1:]
	a.log("return step: %s", s.name)
	a.retBusy = true // a step that changes the power must not finish the rest
	s.run()
	a.retBusy = false
	a.saveState()
	if len(a.retSteps) == 0 {
		a.log("return finished")
		a.refresh()
		return false
	}
	return true
}

// finishReturn runs whatever is left at once: the power went away again,
// another mode starts, or the app is closing.
func (a *app) finishReturn() {
	if len(a.retSteps) == 0 || a.retBusy {
		return
	}
	a.retBusy = true
	steps := a.retSteps
	a.retSteps = nil
	a.retGen++
	a.log("return: finishing %d steps at once", len(steps))
	for _, s := range steps {
		s.run()
	}
	a.saveState()
	a.retBusy = false
}

// returning says whether settings are still on their way back.
func (a *app) returning() bool { return len(a.retSteps) > 0 }

// isNvidiaProc tells the processes of the NVIDIA driver, which are never
// held back: the driver handles the card's power through them.
func isNvidiaProc(name string) bool {
	return strings.HasPrefix(name, "nv") || strings.Contains(name, "nvidia")
}
