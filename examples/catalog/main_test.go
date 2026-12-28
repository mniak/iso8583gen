package main

import (
	"reflect"
	"testing"
)

func TestCatalog(t *testing.T) {
	for _, s := range samples {
		t.Run(s.file+"/"+s.message, func(t *testing.T) {
			_, msg, err := s.roundTrip()
			if err != nil {
				t.Fatal(err)
			}
			if msg.MTI != msg.Spec().MTI || !reflect.DeepEqual(msg.Fields, s.fields) {
				t.Fatalf("unexpected decoded message: %s %#v", msg.MTI, msg.Fields)
			}
		})
	}
}
