package store

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/zodac/LANCensus/internal/config"
)

// Category is a kind of device.
type Category struct {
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

// LabelKind is a kind of label without an icon. It is also the name of its table.
type LabelKind string

// The kinds. An owner is a person whom devices belong to, and a room is where they are.
const (
	Owner LabelKind = "owner"
	Room  LabelKind = "room"
)

// DefaultIcon is what a category without an icon gets.
const DefaultIcon = "cpu"

// Seed fills a new database with the categories, owners and rooms from the settings, and tells whether it did. It does so only once:
// from then on they are edited in the app, and one that was deleted there doesn't come back.
func (s *Store) Seed(ctx context.Context, categories []config.Category, owners, rooms []string) (bool, error) {
	seeded := false
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		result, err := tx.Exec(ctx, "INSERT INTO seeded DEFAULT VALUES ON CONFLICT DO NOTHING")
		if err != nil {
			return fmt.Errorf("find out whether the database is new: %w", err)
		}
		if seeded = result.RowsAffected() > 0; !seeded {
			return nil
		}
		for i, c := range categories {
			if _, err := tx.Exec(ctx, "INSERT INTO category (name, icon, colour) VALUES ($1, $2, $3)", c.Name, c.Icon, colours[i%len(colours)]); err != nil {
				return fmt.Errorf("seed category %q: %w", c.Name, err)
			}
		}
		for kind, names := range map[LabelKind][]string{Owner: owners, Room: rooms} {
			for i, name := range names {
				if _, err := tx.Exec(ctx, "INSERT INTO "+kind.table()+" (name, colour) VALUES ($1, $2)", name, colours[i%len(colours)]); err != nil {
					return fmt.Errorf("seed %s %q: %w", kind, name, err)
				}
			}
		}
		return nil
	})
	return seeded, err
}

func (k LabelKind) table() string {
	return pgx.Identifier{string(k)}.Sanitize()
}

// Categories returns every category, by name.
func (s *Store) Categories(ctx context.Context) ([]Category, error) {
	rows, err := s.pool.Query(ctx, "SELECT id, name, icon, colour FROM category ORDER BY lower(name), id")
	if err != nil {
		return nil, fmt.Errorf("read the categories: %w", err)
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Category])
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

// querier is a transaction, or the pool.
type querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// nextColour returns the preset for a label that comes without a colour: each in turn.
func nextColour(ctx context.Context, db querier, kind LabelKind) (string, error) {
	var count int
	if err := db.QueryRow(ctx, "SELECT count(*) FROM "+kind.table()).Scan(&count); err != nil {
		return "", fmt.Errorf("count the labels of kind %s: %w", kind, err)
	}
	return colours[count%len(colours)], nil
}

// AddCategory creates a category. Without an icon or colour it gets a plain one.
func (s *Store) AddCategory(ctx context.Context, name, icon, colour string) (Category, error) {
	name, err := labelName(name)
	if err != nil {
		return Category{}, err
	}
	if icon == "" {
		icon = DefaultIcon
	}
	if colour == "" {
		if colour, err = nextColour(ctx, s.pool, "category"); err != nil {
			return Category{}, err
		}
	}
	if err = validLook(icon, colour); err != nil {
		return Category{}, err
	}
	c := Category{Name: name, Icon: icon, Colour: colour}
	err = s.pool.QueryRow(ctx, "INSERT INTO category (name, icon, colour) VALUES ($1, $2, $3) RETURNING id", name, icon, colour).Scan(&c.ID)
	return c, labelError(err, "add a category")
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

// UpdateCategory edits a category. Nil leaves a value alone.
func (s *Store) UpdateCategory(ctx context.Context, id int64, name, icon, colour *string) (Category, error) {
	var c Category
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, "SELECT id, name, icon, colour FROM category WHERE id = $1 FOR UPDATE", id).Scan(&c.ID, &c.Name, &c.Icon, &c.Colour)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("read the category: %w", err)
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
		_, err = tx.Exec(ctx, "UPDATE category SET name = $2, icon = $3, colour = $4 WHERE id = $1", id, c.Name, c.Icon, c.Colour)
		return labelError(err, "edit a category")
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
	err := s.pool.QueryRow(ctx, "UPDATE "+kind.table()+" SET name = coalesce($2, name), colour = coalesce($3, colour) WHERE id = $1 RETURNING name, colour",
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
