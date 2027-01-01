package tesla

import (
	"context"
	"errors"
	"strings"

	"github.com/teslamotors/vehicle-command/pkg/account"
	"github.com/teslamotors/vehicle-command/pkg/cache"
	"github.com/teslamotors/vehicle-command/pkg/connector/inet"
	"github.com/teslamotors/vehicle-command/pkg/protocol"
	"github.com/teslamotors/vehicle-command/pkg/vehicle"
)

// order is what to change in the car. What is nil stays as it is.
type order struct {
	climate                 *bool
	target                  *float64
	driver, passenger, rear *int
}

// driver sends signed orders, with the library of Tesla.
type driver struct{ sessions *cache.SessionCache }

func newDriver() *driver { return &driver{cache.New(1)} }

func (d *driver) send(ctx context.Context, k kept, token string, o order) error {
	err := d.try(ctx, k, token, o)
	var status *inet.HTTPError
	switch {
	case err == nil:
		return nil
	case errors.Is(err, inet.ErrVehicleNotAwake):
		return failure{isAsleep, err}
	case errors.Is(err, protocol.ErrKeyNotPaired):
		return failure{notPaired, err}
	case errors.As(err, &status):
		// Its message is the whole answer.
		return failed(reasonFor(status.Code), "the order was answered %d", status.Code)
	case errors.Is(err, context.DeadlineExceeded):
		return failure{noAnswer, err}
	}
	return failure{refused, err}
}

func (d *driver) try(ctx context.Context, k kept, token string, o order) error {
	a, err := account.New(token, "TiviLauncher")
	if err != nil {
		return errors.New("the token cannot be read") // the error holds a part of it
	}
	a.Host = strings.TrimPrefix(k.Base, "https://")
	key := protocol.UnmarshalECDHPrivateKey(k.Key)
	if key == nil {
		return failed(notReady, "no key")
	}
	car, err := a.GetVehicle(ctx, k.VIN, key, d.sessions)
	if err != nil {
		return err
	}
	if err := car.Connect(ctx); err != nil {
		return err
	}
	defer car.Disconnect()
	if err := car.StartSession(ctx, []protocol.Domain{protocol.DomainInfotainment}); err != nil {
		return err
	}
	defer func() { _ = car.UpdateCachedSessions(d.sessions) }() // else the next order starts one again
	if o.climate != nil {
		if *o.climate {
			err = car.ClimateOn(ctx)
		} else {
			err = car.ClimateOff(ctx)
		}
		if err != nil {
			return err
		}
	}
	if o.target != nil {
		if err := car.ChangeClimateTemp(ctx, float32(*o.target), float32(*o.target)); err != nil {
			return err
		}
	}
	if seats := o.seats(); len(seats) > 0 {
		return car.SetSeatHeater(ctx, seats)
	}
	return nil
}

func (o order) seats() map[vehicle.SeatPosition]vehicle.Level {
	seats := make(map[vehicle.SeatPosition]vehicle.Level)
	set := func(level *int, positions ...vehicle.SeatPosition) {
		for _, p := range positions {
			if level != nil {
				seats[p] = vehicle.Level(*level)
			}
		}
	}
	set(o.driver, vehicle.SeatFrontLeft)
	set(o.passenger, vehicle.SeatFrontRight)
	set(o.rear, vehicle.SeatSecondRowLeft, vehicle.SeatSecondRowCenter, vehicle.SeatSecondRowRight)
	return seats
}
