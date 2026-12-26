// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"errors"
	"io"
	"net/http"
	"testing"
)

func TestADoorAnswersWhileItsRoleDoesNot(t *testing.T) {
	t.Parallel()
	answer := func(text string) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, text) })
	}
	address := ""
	door := &Door{Address: "127.0.0.1:0", Closed: answer("closed"), Opened: func(at string) {
		if address != "" {
			t.Error("the door opened twice")
		}
		address = at
	}}
	get := func() string {
		request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://"+address, nil)
		if err != nil {
			t.Fatal(err)
		}
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			return err.Error()
		}
		defer func() { _ = response.Body.Close() }()
		text, _ := io.ReadAll(response.Body)
		return string(text)
	}
	process, stop := context.WithCancel(t.Context())
	defer stop()

	for range 2 { // the second time after a failure of the role
		if err := door.Open(process); err != nil {
			t.Fatal(err)
		}
		if got := get(); got != "closed" {
			t.Errorf("before the role: %q", got)
		}
		began, finish := make(chan struct{}), make(chan struct{})
		role, fail := context.WithCancel(process)
		served, slow := make(chan error, 1), make(chan string, 1)
		door.Answer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			close(began)
			<-finish
			_, _ = io.WriteString(w, "role")
		}))
		go func() { served <- door.Wait(role) }()
		go func() { slow <- get() }()
		<-began
		fail()
		select {
		case err := <-served:
			t.Errorf("the role stopped before its request: %v", err)
		default:
		}
		close(finish)
		if got := <-slow; got != "role" {
			t.Errorf("the request of the role: %q", got)
		}
		if err := <-served; !errors.Is(err, context.Canceled) {
			t.Errorf("Wait: %v", err)
		}
	}

	stop()
	if err := door.Wait(process); !errors.Is(err, context.Canceled) {
		t.Errorf("Wait after the end: %v", err)
	}
	if got := get(); got == "closed" || got == "role" {
		t.Errorf("the door still answers: %q", got)
	}
}

func TestADoorThatCannotOpen(t *testing.T) {
	t.Parallel()
	first := &Door{Address: "127.0.0.1:0", Closed: http.NotFoundHandler()}
	first.Opened = func(address string) {
		second := &Door{Address: address}
		if second.Open(t.Context()) == nil {
			t.Error("two doors at one address")
		}
	}
	if err := first.Open(t.Context()); err != nil {
		t.Fatal(err)
	}
}
