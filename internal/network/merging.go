package network

import (
	"context"
	"crypto/tls"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"pos/internal/merge"
	"pos/internal/replication"
	"pos/internal/variables"
)

// ErrNoCopy means that the other PC could not keep a copy of its data, such as when its disk is full.
var ErrNoCopy = errors.New("the other PC could not keep a copy of its data")

// Comparison is how this PC and the one that is being linked would be together.
type Comparison struct {
	merge.Summary
	OtherID   string
	OtherName string
}

// Compare tells the user what linking both PCs will do, when both have data. The first time it waits for all those of the
// other PC. After that it can be called again, to see how they are after deciding something with InMerge.
func (n *Node) Compare(ctx context.Context) (Comparison, error) {
	var comparison Comparison
	err := n.useMerge(ctx, func(ctx context.Context, asked *pairing) error {
		if !asked.hasAll {
			if err := n.borrow(ctx, asked); err != nil {
				n.closePairing(asked)
				return err
			}
			asked.hasAll = true
		}
		summary, err := asked.merge.Compare(ctx)
		comparison = Comparison{Summary: summary, OtherID: asked.id, OtherName: asked.info.Name}
		return err
	})
	return comparison, err
}

// InMerge runs something with the data of both PCs together, which are still a copy.
func (n *Node) InMerge(ctx context.Context, run func(db *sql.DB)) error {
	return n.useMerge(ctx, func(_ context.Context, asked *pairing) error {
		run(asked.merge.Database())
		return nil
	})
}

// Merge links both PCs, with the products of both. Each one keeps before a copy of its data as they were. It returns how
// many things are left to be reviewed.
func (n *Node) Merge(ctx context.Context, choices merge.Choices) (toReview int, err error) {
	err = n.useMerge(ctx, func(ctx context.Context, asked *pairing) error {
		if !asked.hasAll {
			return errors.New("the data of the other PC are not here yet")
		}
		var err error
		if toReview, err = asked.merge.Join(ctx, choices); err != nil {
			return err
		}
		defer n.closePairing(asked)
		return n.finish(ctx, asked)
	})
	return toReview, err
}

// useMerge is usePairing for when both PCs have data and the code was right.
func (n *Node) useMerge(ctx context.Context, run func(ctx context.Context, asked *pairing) error) error {
	return n.usePairing(ctx, func(ctx context.Context, asked *pairing) error {
		if asked.merge == nil {
			return ErrPairingEnded
		}
		return run(ctx, asked)
	})
}

// borrow adds what the other PC has to the merge.
func (n *Node) borrow(ctx context.Context, asked *pairing) error {
	defer context.AfterFunc(ctx, func() { asked.conn.Close() })()
	for {
		if err := asked.conn.SetDeadline(time.Now().Add(n.timing.silence)); err != nil {
			return fmt.Errorf("%w: %w", ErrPairingEnded, err)
		}
		var received pairMessage
		if err := readMessage(asked.conn, maxMessageBytes, &received); err != nil {
			return fmt.Errorf("%w: get the data of the other PC: %w", ErrPairingEnded, err)
		}
		if received.Batch == nil {
			return nil
		}
		if err := asked.merge.Add(ctx, received.Batch.batch()); err != nil {
			return err
		}
	}
}

// lend is borrow in the other PC, which then waits for the user and keeps a copy of its data.
func (n *Node) lend(ctx context.Context, db *sql.DB, conn *tls.Conn, known replication.Progress) error {
	if err := variables.StateStart(ctx, db); err != nil {
		return err
	}
	var position int64
	for {
		batch, next, err := replication.Next(ctx, db, known, position)
		if err != nil {
			return err
		}
		position = next
		var sent pairMessage
		if len(batch.Events) > 0 {
			sent.Batch = newBatchMessage(batch)
		}
		if err := errors.Join(conn.SetDeadline(time.Now().Add(n.timing.silence)), writeMessage(conn, sent)); err != nil {
			return fmt.Errorf("%w: send the data of this PC: %w", ErrPairingEnded, err)
		}
		if sent.Batch == nil {
			break
		}
	}

	var answer pairMessage
	if err := errors.Join(conn.SetDeadline(time.Now().Add(n.timing.decision)), readMessage(conn, maxHelloBytes, &answer)); err != nil {
		return fmt.Errorf("%w: wait for the user: %w", ErrPairingEnded, err)
	}
	if !answer.IsAccepted {
		return errors.New("the PC did not say that the user wants to go on")
	}
	var said pairMessage
	problem := n.connection.BackUp(ctx, "before-linking")
	if ctx.Err() != nil {
		return ctx.Err() // It is the user of this PC who does not want to go on.
	}
	if problem != nil {
		said.Refusal = "copy"
	}
	return errors.Join(problem, conn.SetDeadline(time.Now().Add(n.timing.saving)), writeMessage(conn, said))
}

// finish waits for the copy of the other PC before changing anything in this one.
func (n *Node) finish(ctx context.Context, asked *pairing) error {
	defer context.AfterFunc(ctx, func() { asked.conn.Close() })()
	if err := asked.conn.SetDeadline(time.Now().Add(n.timing.saving)); err != nil {
		return fmt.Errorf("%w: %w", ErrPairingEnded, err)
	}
	answer, err := exchange(asked.conn, pairMessage{IsAccepted: true})
	if err == nil {
		err = answer.Refusal.err()
	}
	if err != nil {
		return err
	}
	if err := asked.merge.Use(ctx, n.connection); err != nil {
		return err
	}
	db, err := n.connection.Get(ctx)
	if err != nil {
		return err
	}
	// If this fails, linking them again asks nothing, because this PC already has what the other one had.
	return n.link(ctx, db, asked.conn, asked.letsIn, asked.otherPC)
}
