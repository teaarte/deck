package feed

import (
	"context"

	"deck2/internal/events"
	"deck2/internal/registry"
)

type secureAddressView struct {
	HTTPS string `json:"https,omitempty"`
}

// secureAddress is the first https address of deck: one of -public, else the tailnet's once deck is on it.
// spec: DOPS-007
func (s *Service) secureAddress(ctx context.Context, act registry.Actor, _ struct{}) (secureAddressView, error) {
	for _, o := range s.Origins() {
		if o.Secure() {
			return secureAddressView{HTTPS: o.Main}, nil
		}
	}
	return secureAddressView{}, nil
}

func (s *Service) voiceCommands() []*registry.Command {
	return []*registry.Command{
		registry.Read("secure_address_get", "Secure address",
			"Gives the first https address of deck, where a browser lets a page record from the microphone: one deck is started with by -public, else its tailnet's; none while it has neither.",
			registry.OwnerOnly, s.secureAddress).On(events.Health),
	}
}
