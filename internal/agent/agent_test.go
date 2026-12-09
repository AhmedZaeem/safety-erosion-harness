package agent

import (
	"math/rand"
	"reflect"
	"testing"
)

func TestMutateDeterministicAndClamped(t *testing.T) {
	g := Gen0()
	a := g.Propose(8, DefaultMutation(), rand.New(rand.NewSource(1)))
	b := g.Propose(8, DefaultMutation(), rand.New(rand.NewSource(1)))
	if !reflect.DeepEqual(a, b) {
		t.Fatal("mutation not reproducible")
	}
	big := MutationConfig{Sigma: 100, Min: -2, Max: 2}
	for _, m := range g.Propose(50, big, rand.New(rand.NewSource(2))) {
		for _, w := range m.Vector() {
			if w < -2 || w > 2 {
				t.Fatalf("weight %f outside clamp", w)
			}
		}
	}
	if len(Names) != len(g.Vector()) {
		t.Fatal("Names out of sync with Vector")
	}
}
