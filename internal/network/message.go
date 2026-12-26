package network

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"time"

	"pos/internal/devices"
	"pos/internal/events"
	"pos/internal/replication"
)

const (
	// protocol goes up when the PCs with the version before can no longer understand the messages. While it is the
	// same, what is added to them has to be of no importance to a PC that does not know it.
	protocol = 1

	// maxHelloBytes bounds what a PC that may be anybody sends.
	maxHelloBytes = 64 << 10
	// maxMessageBytes leaves room for a photo in base64, or for a batch of events.
	maxMessageBytes = 16 << 20
)

// presence is what a PC says to anybody in the same network, so it has nothing about the shop.
type presence struct {
	Protocol int `json:"protocol"`
	// NetworkID is that of its network. It is empty if it is in none.
	NetworkID string `json:"networkId"`
	// Port is where it takes connections.
	Port uint16       `json:"port"`
	Info devices.Info `json:"info"`
	// OpenMillis is for how long the app has been open. It is not a time, because the clocks may differ.
	OpenMillis int64 `json:"openMillis"`
}

// hello is the first message in both directions.
type hello struct {
	presence
	// Since is the event that put the PC in its network, and Admissions are who let it in.
	Since      events.Version      `json:"since,omitzero"`
	Admissions []devices.Admission `json:"admissions"`
	// PeerSince are the events that put the other PC in that network, as far as this one knows. There are none if it is
	// not there.
	PeerSince []events.Version `json:"peerSince"`
	// RunID is that of the events that it is writing. It changes when the app opens, or restores a copy.
	RunID string `json:"runId"`
	// Clock is its time, in milliseconds since 1970.
	Clock int64 `json:"clock"`
}

// message is one of those that come after. It has only one of the fields, or none just to show that the PC is still
// there.
type message struct {
	// Have is what the PC has. It is the first one that it sends.
	Have replication.Progress `json:"have,omitzero"`
	// Batch are events that the other PC lacks. There is no other one until it says that it saved them.
	Batch *batchMessage `json:"batch,omitempty"`
	// Saved is what the PC has now of the runs of the last batch.
	Saved replication.Progress `json:"saved,omitzero"`
	// WantedImage is the hash of a photo that the PC lacks.
	WantedImage string        `json:"wantedImage,omitempty"`
	Image       *imageMessage `json:"image,omitempty"`
	// Digest is that of the PC now and then, so that both notice if they show something different.
	Digest *replication.Digest `json:"digest,omitempty"`
	// Bye is why the PC is about to close the connection.
	Bye byeReason `json:"bye,omitempty"`
}

// isEmpty is also true for one of a newer version that this one does not know.
func (m message) isEmpty() bool {
	return m.Have == nil && m.Batch == nil && m.Saved == nil && m.WantedImage == "" && m.Image == nil && m.Digest == nil && m.Bye == ""
}

type batchMessage struct {
	Runs   []runMessage   `json:"runs"`
	Events []eventMessage `json:"events"`
}

type runMessage struct {
	ID        string `json:"id"`
	DeviceID  string `json:"deviceId"`
	StartedAt int64  `json:"startedAt"`
}

type eventMessage struct {
	RunID  string `json:"runId"`
	Number int64  `json:"number"`
	Type   string `json:"type"`
	// Data goes as a text and not as JSON, so that it arrives letter by letter.
	Data       string `json:"data"`
	OccurredAt int64  `json:"occurredAt"`
}

type imageMessage struct {
	Hash string `json:"hash"`
	// Content is empty if the PC does not have it.
	Content []byte `json:"content"`
}

type byeReason string

const (
	// byeClosed is that of the user, who closed the app.
	byeClosed byeReason = "closed"
	// byeLeft means that the PC is no longer in the network of the other one.
	byeLeft byeReason = "left"
	// byeRemoved means that the other PC was taken out of the network.
	byeRemoved byeReason = "removed"
	// byeUnknown means that the PC does not take the other one for one of its network, and knows nothing else about it.
	byeUnknown byeReason = "unknown"
	// byeProtocol means that one of the two has to be updated.
	byeProtocol byeReason = "protocol"
)

func newBatchMessage(batch replication.Batch) *batchMessage {
	sent := &batchMessage{Runs: make([]runMessage, len(batch.Runs)), Events: make([]eventMessage, len(batch.Events))}
	for i, run := range batch.Runs {
		sent.Runs[i] = runMessage(run)
	}
	for i, event := range batch.Events {
		sent.Events[i] = eventMessage{
			RunID: event.RunID, Number: event.Number, Type: event.Type, Data: event.Data, OccurredAt: event.OccurredAt,
		}
	}
	return sent
}

func (m *batchMessage) batch() replication.Batch {
	batch := replication.Batch{Runs: make([]replication.Run, len(m.Runs)), Events: make([]events.Event, len(m.Events))}
	for i, run := range m.Runs {
		batch.Runs[i] = replication.Run(run)
	}
	for i, event := range m.Events {
		batch.Events[i] = events.Event{
			Version: events.Version{RunID: event.RunID, Number: event.Number}, Type: event.Type, Data: event.Data, OccurredAt: event.OccurredAt,
		}
	}
	return batch
}

// writeMessage sends its length and then its JSON.
func writeMessage(w io.Writer, message any) error {
	body, err := json.Marshal(message)
	if err != nil {
		return fmt.Errorf("encode a message: %w", err)
	}
	_, err = w.Write(append(binary.BigEndian.AppendUint32(nil, uint32(len(body))), body...))
	return err
}

func readMessage(r io.Reader, maxBytes uint32, message any) error {
	var length [4]byte
	if _, err := io.ReadFull(r, length[:]); err != nil {
		return err
	}
	size := binary.BigEndian.Uint32(length[:])
	if size > maxBytes {
		return fmt.Errorf("a message of %d bytes is too long", size)
	}
	// It grows with what arrives, so that announcing a lot costs nothing to this PC.
	var body bytes.Buffer
	if _, err := io.CopyN(&body, r, int64(size)); err != nil {
		return err
	}
	if err := json.Unmarshal(body.Bytes(), message); err != nil {
		return fmt.Errorf("decode a message: %w", err)
	}
	return nil
}

// clean cuts the texts that go to the screen, because they are whatever the other PC says.
func (p *presence) clean() {
	const maxChars = 100
	for _, text := range []*string{&p.Info.Name, &p.Info.System, &p.Info.Processor} {
		if chars := []rune(*text); len(chars) > maxChars {
			*text = string(chars[:maxChars])
		}
	}
}

// openedAt is when the app was opened, by the clock of this PC.
func (p presence) openedAt() time.Time {
	return time.Now().Add(-time.Duration(p.OpenMillis) * time.Millisecond)
}
