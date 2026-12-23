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

// Owner is a person whom devices belong to.
type Owner struct {
	ID              int64  `json:"id"`
	Name            string `json:"name"`
	FromEnvironment bool   `json:"fromEnvironment"`
}

const (
	defaultIcon = "device"

	fromEnvironment = ConflictError("this one comes from the app's settings: change it there")
)

// Seed makes the categories and owners from the settings exist. One that is no longer in the settings stays, as an ordinary one.
func (s *Store) Seed(ctx context.Context, categories []config.Category, owners []string) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		names, people := []string{}, append([]string{}, owners...) // never nil, which SQL would take as unknown
		for i, c := range categories {
			names = append(names, c.Name)
			if _, err := tx.Exec(ctx, `
				INSERT INTO category (name, icon, colour, from_environment) VALUES ($1, $2, $3, true)
				ON CONFLICT (name) DO UPDATE SET icon = excluded.icon, colour = excluded.colour, from_environment = true`,
				c.Name, c.Icon, Colours[i%len(Colours)]); err != nil {
				return fmt.Errorf("seed category %q: %w", c.Name, err)
			}
		}
		for _, name := range owners {
			if _, err := tx.Exec(ctx, `
				INSERT INTO owner (name, from_environment) VALUES ($1, true)
				ON CONFLICT (name) DO UPDATE SET from_environment = true`, name); err != nil {
				return fmt.Errorf("seed owner %q: %w", name, err)
			}
		}
		if _, err := tx.Exec(ctx, "UPDATE category SET from_environment = false WHERE from_environment AND name <> ALL ($1)", names); err != nil {
			return fmt.Errorf("release the old categories: %w", err)
		}
		if _, err := tx.Exec(ctx, "UPDATE owner SET from_environment = false WHERE from_environment AND name <> ALL ($1)", people); err != nil {
			return fmt.Errorf("release the old owners: %w", err)
		}
		return nil
	})
}

// Categories returns every category, by name.
func (s *Store) Categories(ctx context.Context) ([]Category, error) {
	rows, err := s.pool.Query(ctx, "SELECT id, name, icon, colour, from_environment FROM category ORDER BY lower(name), id")
	if err != nil {
		return nil, fmt.Errorf("read the categories: %w", err)
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Category])
}

// Owners returns every owner, by name.
func (s *Store) Owners(ctx context.Context) ([]Owner, error) {
	rows, err := s.pool.Query(ctx, "SELECT id, name, from_environment FROM owner ORDER BY lower(name), id")
	if err != nil {
		return nil, fmt.Errorf("read the owners: %w", err)
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Owner])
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

// AddOwner creates an owner.
func (s *Store) AddOwner(ctx context.Context, name string) (Owner, error) {
	name, err := labelName(name)
	if err != nil {
		return Owner{}, err
	}
	o := Owner{Name: name}
	err = s.pool.QueryRow(ctx, "INSERT INTO owner (name) VALUES ($1) RETURNING id", name).Scan(&o.ID)
	return o, labelError(err, "add an owner")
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

// UpdateOwner renames an owner.
func (s *Store) UpdateOwner(ctx context.Context, id int64, name string) (Owner, error) {
	name, err := labelName(name)
	if err != nil {
		return Owner{}, err
	}
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := editable(ctx, tx, "owner", id); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, "UPDATE owner SET name = $2 WHERE id = $1", id, name)
		return labelError(err, "rename an owner")
	})
	return Owner{ID: id, Name: name}, err
}

// DeleteCategory deletes a category. Its devices are left without one.
func (s *Store) DeleteCategory(ctx context.Context, id int64) error {
	return s.deleteLabel(ctx, "category", id)
}

// DeleteOwner deletes an owner. Their devices are left without one.
func (s *Store) DeleteOwner(ctx context.Context, id int64) error {
	return s.deleteLabel(ctx, "owner", id)
}

func (s *Store) deleteLabel(ctx context.Context, table string, id int64) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := editable(ctx, tx, table, id); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "DELETE FROM "+pgx.Identifier{table}.Sanitize()+" WHERE id = $1", id); err != nil {
			return fmt.Errorf("delete from %s: %w", table, err)
		}
		return nil
	})
}

// editable locks a category or owner, and refuses one from the settings.
func editable(ctx context.Context, tx pgx.Tx, table string, id int64) error {
	var seeded bool
	err := tx.QueryRow(ctx, "SELECT from_environment FROM "+pgx.Identifier{table}.Sanitize()+" WHERE id = $1 FOR UPDATE", id).Scan(&seeded)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return ErrNotFound
	case err != nil:
		return fmt.Errorf("read from %s: %w", table, err)
	case seeded:
		return fromEnvironment
	default:
		return nil
	}
}
