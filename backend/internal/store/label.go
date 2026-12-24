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
	ID              int64  `json:"id"`
	Name            string `json:"name"`
	Icon            string `json:"icon"`
	Colour          string `json:"colour"`
	FromEnvironment bool   `json:"fromEnvironment"`
}

// Label is an owner or a room: only a name.
type Label struct {
	ID              int64  `json:"id"`
	Name            string `json:"name"`
	FromEnvironment bool   `json:"fromEnvironment"`
}

// LabelKind is a kind of label that is only a name. It is also the name of its table.
type LabelKind string

// The kinds. An owner is a person whom devices belong to, and a room is where they are.
const (
	Owner LabelKind = "owner"
	Room  LabelKind = "room"
)

const (
	defaultIcon = "cpu"

	fromEnvironment = ConflictError("this one comes from an environment variable: change it there")
)

// Seed makes the categories, owners and rooms from the settings exist. One that is no longer in the settings stays, as an ordinary one.
func (s *Store) Seed(ctx context.Context, categories []config.Category, owners, rooms []string) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		names := []string{} // never nil, which SQL would take as unknown
		for i, c := range categories {
			names = append(names, c.Name)
			if _, err := tx.Exec(ctx, `
				INSERT INTO category (name, icon, colour, from_environment) VALUES ($1, $2, $3, true)
				ON CONFLICT (name) DO UPDATE SET icon = excluded.icon, colour = excluded.colour, from_environment = true`,
				c.Name, c.Icon, Colours[i%len(Colours)]); err != nil {
				return fmt.Errorf("seed category %q: %w", c.Name, err)
			}
		}
		if _, err := tx.Exec(ctx, "UPDATE category SET from_environment = false WHERE from_environment AND name <> ALL ($1)", names); err != nil {
			return fmt.Errorf("release the old categories: %w", err)
		}
		if err := seedLabels(ctx, tx, Owner, owners); err != nil {
			return err
		}
		return seedLabels(ctx, tx, Room, rooms)
	})
}

func seedLabels(ctx context.Context, tx pgx.Tx, kind LabelKind, names []string) error {
	for _, name := range names {
		if _, err := tx.Exec(ctx, "INSERT INTO "+kind.table()+` (name, from_environment) VALUES ($1, true)
			ON CONFLICT (name) DO UPDATE SET from_environment = true`, name); err != nil {
			return fmt.Errorf("seed %s %q: %w", kind, name, err)
		}
	}
	names = append([]string{}, names...) // never nil, which SQL would take as unknown
	if _, err := tx.Exec(ctx, "UPDATE "+kind.table()+" SET from_environment = false WHERE from_environment AND name <> ALL ($1)", names); err != nil {
		return fmt.Errorf("release the old labels of kind %s: %w", kind, err)
	}
	return nil
}

func (k LabelKind) table() string {
	return pgx.Identifier{string(k)}.Sanitize()
}

// Categories returns every category, by name.
func (s *Store) Categories(ctx context.Context) ([]Category, error) {
	rows, err := s.pool.Query(ctx, "SELECT id, name, icon, colour, from_environment FROM category ORDER BY lower(name), id")
	if err != nil {
		return nil, fmt.Errorf("read the categories: %w", err)
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Category])
}

// Labels returns every label of a kind, by name.
func (s *Store) Labels(ctx context.Context, kind LabelKind) ([]Label, error) {
	rows, err := s.pool.Query(ctx, "SELECT id, name, from_environment FROM "+kind.table()+" ORDER BY lower(name), id")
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
	if !iconName.MatchString(icon) {
		return InvalidError("an icon's name has only lower-case letters, digits and hyphens")
	}
	if !slices.Contains(Colours, colour) {
		return InvalidError("the colour must be one of " + strings.Join(Colours, ", "))
	}
	return nil
}

// AddCategory creates a category. Without an icon or colour it gets a plain one.
func (s *Store) AddCategory(ctx context.Context, name, icon, colour string) (Category, error) {
	name, err := labelName(name)
	if err != nil {
		return Category{}, err
	}
	if icon == "" {
		icon = defaultIcon
	}
	if colour == "" {
		var count int
		if err = s.pool.QueryRow(ctx, "SELECT count(*) FROM category").Scan(&count); err != nil {
			return Category{}, fmt.Errorf("count the categories: %w", err)
		}
		colour = Colours[count%len(Colours)]
	}
	if err = validLook(icon, colour); err != nil {
		return Category{}, err
	}
	c := Category{Name: name, Icon: icon, Colour: colour}
	err = s.pool.QueryRow(ctx, "INSERT INTO category (name, icon, colour) VALUES ($1, $2, $3) RETURNING id", name, icon, colour).Scan(&c.ID)
	return c, labelError(err, "add a category")
}

// AddLabel creates a label.
func (s *Store) AddLabel(ctx context.Context, kind LabelKind, name string) (Label, error) {
	name, err := labelName(name)
	if err != nil {
		return Label{}, err
	}
	l := Label{Name: name}
	err = s.pool.QueryRow(ctx, "INSERT INTO "+kind.table()+" (name) VALUES ($1) RETURNING id", name).Scan(&l.ID)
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
		if err := editable(ctx, tx, "category", id); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, "SELECT id, name, icon, colour FROM category WHERE id = $1", id).Scan(&c.ID, &c.Name, &c.Icon, &c.Colour); err != nil {
			return fmt.Errorf("read the category: %w", err)
		}
		for _, change := range []struct{ value, to *string }{{&c.Name, name}, {&c.Icon, icon}, {&c.Colour, colour}} {
			if change.to != nil {
				*change.value = *change.to
			}
		}
		var err error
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

// RenameLabel renames a label.
func (s *Store) RenameLabel(ctx context.Context, kind LabelKind, id int64, name string) (Label, error) {
	name, err := labelName(name)
	if err != nil {
		return Label{}, err
	}
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := editable(ctx, tx, kind, id); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, "UPDATE "+kind.table()+" SET name = $2 WHERE id = $1", id, name)
		return labelError(err, "rename in "+string(kind))
	})
	return Label{ID: id, Name: name}, err
}

// DeleteCategory deletes a category. Its devices are left without one.
func (s *Store) DeleteCategory(ctx context.Context, id int64) error {
	return s.DeleteLabel(ctx, "category", id)
}

// DeleteLabel deletes a label. Its devices are left without one.
func (s *Store) DeleteLabel(ctx context.Context, kind LabelKind, id int64) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := editable(ctx, tx, kind, id); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "DELETE FROM "+kind.table()+" WHERE id = $1", id); err != nil {
			return fmt.Errorf("delete from %s: %w", kind, err)
		}
		return nil
	})
}

// editable locks a category or label, and refuses one from the settings.
func editable(ctx context.Context, tx pgx.Tx, kind LabelKind, id int64) error {
	var seeded bool
	err := tx.QueryRow(ctx, "SELECT from_environment FROM "+kind.table()+" WHERE id = $1 FOR UPDATE", id).Scan(&seeded)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return ErrNotFound
	case err != nil:
		return fmt.Errorf("read from %s: %w", kind, err)
	case seeded:
		return fromEnvironment
	default:
		return nil
	}
}
