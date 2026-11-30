package fullkey

import "testing"

func TestDecider(t *testing.T) {
	type step struct {
		vk            uint32
		up, mods, own bool
		swallow, tog  bool
	}
	cases := map[string][]step{
		"bajar y soltar": {
			{vk: vkF11, own: true, swallow: true, tog: true},
			{vk: vkF11, up: true, own: true, swallow: true},
		},
		"la repetición no alterna de nuevo": {
			{vk: vkF11, own: true, swallow: true, tog: true},
			{vk: vkF11, own: true, swallow: true},
			{vk: vkF11, own: true, swallow: true},
			{vk: vkF11, up: true, own: true, swallow: true},
			{vk: vkF11, own: true, swallow: true, tog: true},
		},
		"con modificadores sigue su camino": {
			{vk: vkF11, mods: true, own: true},
			{vk: vkF11, up: true, mods: true, own: true},
		},
		"otra aplicación en primer plano": {
			{vk: vkF11},
			{vk: vkF11, up: true},
		},
		"otra tecla": {
			{vk: 0x79, own: true}, // F10
		},
		"soltar sin haber bajado en osat no se traga": {
			{vk: vkF11, up: true, own: true},
		},
	}
	for name, steps := range cases {
		var d decider
		for i, s := range steps {
			sw, tg := d.key(s.vk, s.up, s.mods, s.own)
			if sw != s.swallow || tg != s.tog {
				t.Errorf("%s, paso %d: swallow=%v toggle=%v, se esperaba %v %v", name, i, sw, tg, s.swallow, s.tog)
			}
		}
	}
}
