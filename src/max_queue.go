package src

import "time"

const maxQueuePrefetch = 4

type maxEventKind int

const (
	maxEventNew maxEventKind = iota
	maxEventEdited
	maxEventDeleted
)

type maxEvent struct {
	kind     maxEventKind
	message  Message
	started  bool
	prepared chan struct{}
	content  *preparedMessage
}

type maxChatQueue struct {
	events []*maxEvent
}

func messageBefore(a, b Message) bool {
	at, bt := GetMessageTime(a), GetMessageTime(b)
	if at != bt {
		return at < bt
	}
	return a.ID < b.ID
}

func (b *Bridge) enqueueMax(kind maxEventKind, message Message) {
	b.queuesMu.Lock()
	defer b.queuesMu.Unlock()

	if b.stopping.Load() {
		return
	}

	if kind == maxEventNew {
		if b.queuedMessages[message.ID] {
			b.log.Debugf("Message %d is already queued, skipping duplicate", message.ID)
			return
		}
		b.queuedMessages[message.ID] = true
	}

	queue, running := b.queues[message.ChatID]
	if !running {
		queue = &maxChatQueue{}
		b.queues[message.ChatID] = queue
		go b.runMaxQueue(message.ChatID, queue)
	}

	event := &maxEvent{kind: kind, message: message, prepared: make(chan struct{})}
	position := len(queue.events)
	if kind == maxEventNew {
		for position > 0 {
			previous := queue.events[position-1]
			if previous.kind != maxEventNew || !messageBefore(message, previous.message) {
				break
			}
			position--
		}
	}
	queue.events = append(queue.events, nil)
	copy(queue.events[position+1:], queue.events[position:])
	queue.events[position] = event

	b.log.Debugf("Message %d from chat %d queued (%d in queue)", message.ID, message.ChatID, len(queue.events))
	b.prefetchLocked(queue)
}

func (b *Bridge) prefetchLocked(queue *maxChatQueue) {
	count := 0
	for _, event := range queue.events {
		if event.kind != maxEventNew {
			continue
		}
		if count++; count > maxQueuePrefetch {
			return
		}
		b.startPreparing(event)
	}
}

func (b *Bridge) startPreparing(event *maxEvent) {
	if event.started {
		return
	}
	event.started = true
	go func() {
		defer close(event.prepared)
		defer func() {
			if r := recover(); r != nil {
				b.log.Errorf("PANIC in preparing of message %d: %v", event.message.ID, r)
			}
		}()
		event.content = b.prepareMessage(event.message)
	}()
}

func (b *Bridge) runMaxQueue(chatID int, queue *maxChatQueue) {
	for {
		b.queuesMu.Lock()
		if len(queue.events) == 0 || b.stopping.Load() {
			delete(b.queues, chatID)
			b.queuesMu.Unlock()
			return
		}
		b.active.Add(1)
		event := queue.events[0]
		queue.events[0] = nil
		queue.events = queue.events[1:]
		if event.kind == maxEventNew {
			b.startPreparing(event)
		}
		b.prefetchLocked(queue)
		b.queuesMu.Unlock()

		b.handleMaxEvent(event)
		b.active.Done()

		if event.kind == maxEventNew {
			b.queuesMu.Lock()
			delete(b.queuedMessages, event.message.ID)
			b.queuesMu.Unlock()
		}
	}
}

func (b *Bridge) handleMaxEvent(event *maxEvent) {
	defer func() {
		if r := recover(); r != nil {
			b.log.Errorf("PANIC in handling of message %d from chat %d: %v", event.message.ID, event.message.ChatID, r)
		}
	}()

	switch event.kind {
	case maxEventNew:
		<-event.prepared
		content := event.content
		if content == nil {
			content = b.prepareMessage(event.message)
		}
		b.deliverMessage(event.message, content)
	case maxEventEdited:
		b.handleEditedMessage(event.message)
	case maxEventDeleted:
		b.handleDeletedMessage(event.message)
	}
}

func (b *Bridge) routedChat(chatID int) bool {
	return b.config.AutoTopicsChatID != 0 || b.sender.FindRoute(chatID) != nil
}

func (b *Bridge) onMaxMessage(message Message) {
	if message.CID != nil {
		if _, own := b.pendingCIDs.Load(int64(*message.CID)); own {
			b.log.Debugf("Message %d was sent from Telegram, skipping", message.ID)
			return
		}
	}
	if b.routedChat(message.ChatID) {
		b.recent.Add(message)
		b.enqueueMax(maxEventNew, message)
	}
}

func (b *Bridge) onMaxEdited(message Message) {
	if b.routedChat(message.ChatID) {
		b.recent.Add(message)
		b.enqueueMax(maxEventEdited, message)
	}
}

func (b *Bridge) onMaxDeleted(message Message) {
	if b.routedChat(message.ChatID) {
		b.enqueueMax(maxEventDeleted, message)
	}
}

func (b *Bridge) onMaxDeletedIDs(chatID int, messageIDs []int) {
	if !b.routedChat(chatID) {
		return
	}
	for _, id := range messageIDs {
		message, known := b.recent.Get(id)
		if !known {
			message = Message{ID: id, ChatID: chatID}
		}
		message.Status = MessageStatusREMOVED
		message.UpdateTime = nil
		b.enqueueMax(maxEventDeleted, message)
	}
}

func (b *Bridge) Stop(timeout time.Duration) {
	b.queuesMu.Lock()
	b.stopping.Store(true)
	pending := 0
	for _, queue := range b.queues {
		pending += len(queue.events)
	}
	b.queuesMu.Unlock()

	b.telegramMu.Lock()
	pending += len(b.telegramJobs)
	b.telegramMu.Unlock()

	done := make(chan struct{})
	go func() {
		b.active.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(timeout):
		b.log.Warnf("Sending of the current message did not finish in %v", timeout)
	}

	if pending > 0 {
		b.log.Warnf("%d queued message(s) were not sent, messages from MAX will be sent by the history synchronization on the next start", pending)
	}
	b.client.Stop()
}
