package store

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/zodac/LANCensus/internal/config"
)

// DeviceType is what a device is, such as a phone. It is the only label with an icon.
type DeviceType struct {
	ID     int64  `json:"id"`
	Name   string `json:"name"`
	Icon   string `json:"icon"`
	Colour string `json:"colour"`
}

// Label is an owner or a room.
type Label struct {
	ID     int64  `json:"id"`
	Name   string `json:"name"`
	Colour string `json:"colour"`
}

// LabelKind is a kind of label. It is also the name of its table, with an underscore for a space.
type LabelKind string

// The kinds. An owner is a person whom devices belong to, and a room is where they are.
const (
	DeviceTypeKind LabelKind = "device type"
	Owner          LabelKind = "owner"
	Room           LabelKind = "room"
)

// DefaultIcon is what a device type without an icon gets.
const DefaultIcon = "cpu"

// colours are the names of the preset colours of device types, owners and rooms. The interface gives each a shade for its dark and light
// themes. Any other colour is a code, such as #1e90ff.
var colours = []string{"sky", "violet", "amber", "green", "pink", "teal", "orange", "indigo", "lime", "red"}

var customColour = regexp.MustCompile(`^#[0-9a-f]{6}$`)

// Seed fills a new database with the device types, owners and rooms from the settings, and tells whether it did. It does so only once:
// from then on they are edited in the app, and one that was deleted there doesn't come back.
func (s *Store) Seed(ctx context.Context, deviceTypes []config.DeviceType, owners, rooms []string) (bool, error) {
	seeded := false
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		result, err := tx.Exec(ctx, "INSERT INTO seeded DEFAULT VALUES ON CONFLICT DO NOTHING")
		if err != nil {
			return fmt.Errorf("find out whether the database is new: %w", err)
		}
		if seeded = result.RowsAffected() > 0; !seeded {
			return nil
		}
		for i, c := range deviceTypes {
			if _, err := tx.Exec(ctx, "INSERT INTO device_type (name, icon, colour) VALUES ($1, $2, $3)",
				c.Name, c.Icon, colours[i%len(colours)]); err != nil {
				return fmt.Errorf("seed device type %q: %w", c.Name, err)
			}
		}
		if err := seedLabels(ctx, tx, Owner, owners); err != nil {
			return err
		}
		return seedLabels(ctx, tx, Room, rooms)
	})
	return seeded, err
}

func seedLabels(ctx context.Context, tx pgx.Tx, kind LabelKind, names []string) error {
	for i, name := range names {
		if _, err := tx.Exec(ctx, "INSERT INTO "+kind.table()+" (name, colour) VALUES ($1, $2)", name, colours[i%len(colours)]); err != nil {
			return fmt.Errorf("seed %s %q: %w", kind, name, err)
		}
	}
	return nil
}

func (k LabelKind) table() string {
	return pgx.Identifier{strings.ReplaceAll(string(k), " ", "_")}.Sanitize()
}

// DeviceTypes returns every device type, by name.
func (s *Store) DeviceTypes(ctx context.Context) ([]DeviceType, error) {
	rows, err := s.pool.Query(ctx, "SELECT id, name, icon, colour FROM device_type ORDER BY lower(name), id")
	if err != nil {
		return nil, fmt.Errorf("read the device types: %w", err)
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[DeviceType])
}

// Labels returns every label of a kind, by name.
func (s *Store) Labels(ctx context.Context, kind LabelKind) ([]Label, error) {
	rows, err := s.pool.Query(ctx, "SELECT id, name, colour FROM "+kind.table()+" ORDER BY lower(name), id")
	if err != nil {
		return nil, fmt.Errorf("read the labels of kind %s: %w", kind, err)
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Label])
}

func labelName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", InvalidError("a name is needed")
	}
	return name, validText("name", name, longestName)
}

func validLook(icon, colour string) error {
	if !config.ValidIcon(icon) {
		return InvalidError("an icon's name has at most 50 characters: lower-case letters, digits and hyphens")
	}
	return validColour(colour)
}

func validColour(colour string) error {
	if !slices.Contains(colours, colour) && !customColour.MatchString(colour) {
		return InvalidError("the colour must be a code such as #1e90ff, or one of " + strings.Join(colours, ", "))
	}
	return nil
}

// nextColour returns the preset for a label that comes without a colour: each in turn.
func nextColour(ctx context.Context, db querier, kind LabelKind) (string, error) {
	var count int
	if err := db.QueryRow(ctx, "SELECT count(*) FROM "+kind.table()).Scan(&count); err != nil {
		return "", fmt.Errorf("count the labels of kind %s: %w", kind, err)
	}
	return colours[count%len(colours)], nil
}

// AddDeviceType creates a device type. Without an icon or colour it gets a plain one.
func (s *Store) AddDeviceType(ctx context.Context, name, icon, colour string) (DeviceType, error) {
	name, err := labelName(name)
	if err != nil {
		return DeviceType{}, err
	}
	if icon == "" {
		icon = DefaultIcon
	}
	if colour == "" {
		if colour, err = nextColour(ctx, s.pool, DeviceTypeKind); err != nil {
			return DeviceType{}, err
		}
	}
	if err = validLook(icon, colour); err != nil {
		return DeviceType{}, err
	}
	c := DeviceType{Name: name, Icon: icon, Colour: colour}
	err = s.pool.QueryRow(ctx, "INSERT INTO device_type (name, icon, colour) VALUES ($1, $2, $3) RETURNING id", name, icon, colour).Scan(&c.ID)
	return c, labelError(err, "add a device type")
}

// AddLabel creates a label. Without a colour it gets the next preset.
func (s *Store) AddLabel(ctx context.Context, kind LabelKind, name, colour string) (Label, error) {
	name, err := labelName(name)
	if err != nil {
		return Label{}, err
	}
	if colour == "" {
		if colour, err = nextColour(ctx, s.pool, kind); err != nil {
			return Label{}, err
		}
	}
	if err = validColour(colour); err != nil {
		return Label{}, err
	}
	l := Label{Name: name, Colour: colour}
	err = s.pool.QueryRow(ctx, "INSERT INTO "+kind.table()+" (name, colour) VALUES ($1, $2) RETURNING id", name, colour).Scan(&l.ID)
	return l, labelError(err, "add to "+string(kind))
}

func labelError(err error, what string) error {
	switch {
	case err == nil:
		return nil
	case isCode(err, uniqueViolation):
		return ConflictError("that name is already in use")
	default:
		return fmt.Errorf("%s: %w", what, err)
	}
}

// UpdateDeviceType edits a device type. Nil leaves a value alone.
func (s *Store) UpdateDeviceType(ctx context.Context, id int64, name, icon, colour *string) (DeviceType, error) {
	var c DeviceType
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		found := tx.QueryRow(ctx, "SELECT id, name, icon, colour FROM device_type WHERE id = $1 FOR UPDATE", id)
		err := found.Scan(&c.ID, &c.Name, &c.Icon, &c.Colour)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("read the device type: %w", err)
		}
		for _, change := range []struct{ value, to *string }{{&c.Name, name}, {&c.Icon, icon}, {&c.Colour, colour}} {
			if change.to != nil {
				*change.value = *change.to
			}
		}
		if c.Name, err = labelName(c.Name); err != nil {
			return err
		}
		if err = validLook(c.Icon, c.Colour); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, "UPDATE device_type SET name = $2, icon = $3, colour = $4 WHERE id = $1", id, c.Name, c.Icon, c.Colour)
		return labelError(err, "edit a device type")
	})
	return c, err
}

// UpdateLabel edits a label. Nil leaves a value alone.
func (s *Store) UpdateLabel(ctx context.Context, kind LabelKind, id int64, name, colour *string) (Label, error) {
	if name != nil {
		plain, err := labelName(*name)
		if err != nil {
			return Label{}, err
		}
		name = &plain
	}
	if colour != nil {
		if err := validColour(*colour); err != nil {
			return Label{}, err
		}
	}
	l := Label{ID: id}
	err := s.pool.QueryRow(ctx, "UPDATE "+kind.table()+`
		SET name = coalesce($2, name), colour = coalesce($3, colour) WHERE id = $1 RETURNING name, colour`,
		id, name, colour).Scan(&l.Name, &l.Colour)
	if errors.Is(err, pgx.ErrNoRows) {
		return Label{}, ErrNotFound
	}
	return l, labelError(err, "edit in "+string(kind))
}

// DeleteLabel deletes a label, and returns its name. Its devices are left without one.
func (s *Store) DeleteLabel(ctx context.Context, kind LabelKind, id int64) (string, error) {
	var name string
	err := s.pool.QueryRow(ctx, "DELETE FROM "+kind.table()+" WHERE id = $1 RETURNING name", id).Scan(&name)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("delete from %s: %w", kind, err)
	}
	return name, nil
}
