package app

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"github.com/la5nta/pat/api/types"
	"github.com/la5nta/pat/internal/debug"
)

const (
	PromptKindBusyChannel          = types.PromptKindBusyChannel
	PromptKindMultiSelect          = types.PromptKindMultiSelect
	PromptKindPassword             = types.PromptKindPassword
	PromptKindPreAccountActivation = types.PromptKindPreAccountActivation
	PromptKindAccountActivation    = types.PromptKindAccountActivation
)

type (
	PromptResponse = types.PromptResponse
	PromptKind     = types.PromptKind
	PromptOption   = types.PromptOption
)

type Prompt struct {
	types.Prompt

	hub    *PromptHub
	resp   chan PromptResponse
	answer chan PromptResponse
	ctx    context.Context
	cancel context.CancelFunc
}

type Prompter interface{ Prompt(Prompt) }

func (p Prompt) Done() <-chan struct{} { return p.ctx.Done() }
func (p Prompt) Err() error            { return p.ctx.Err() }
func (p Prompt) Respond(val string, err error) {
	if p.Err() == nil {
		p.hub.Respond(p.ID, val, err)
	}
}

type PromptHub struct {
	c    chan *Prompt
	done chan struct{}

	closeOnce sync.Once
	mu        sync.RWMutex
	prompters map[Prompter]struct{}
	pending   map[string]*Prompt
	ids       atomic.Uint64
}

func NewPromptHub() *PromptHub {
	p := &PromptHub{
		c:       make(chan *Prompt),
		done:    make(chan struct{}),
		pending: make(map[string]*Prompt),
	}
	go p.loop()
	return p
}

func (p *PromptHub) Close() error {
	if p == nil {
		return nil
	}
	p.closeOnce.Do(func() { close(p.done) })
	return nil
}

func (p *PromptHub) AddPrompter(prompters ...Prompter) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.prompters == nil {
		p.prompters = make(map[Prompter]struct{}, len(prompters))
	}
	for _, prompter := range prompters {
		p.prompters[prompter] = struct{}{}
	}
}

func (p *PromptHub) loop() {
	defer debug.Printf("PromptHub run loop stopped")
	for {
		var prompt *Prompt
		select {
		case <-p.done:
			return
		case prompt = <-p.c:
		}
		debug.Printf("New prompt: %#v", prompt)
		var resp PromptResponse
		select {
		case <-p.done:
			resp = PromptResponse{ID: prompt.ID, Err: context.Canceled}
		case <-prompt.ctx.Done():
			resp = PromptResponse{ID: prompt.ID, Err: prompt.ctx.Err()}
		case resp = <-prompt.answer:
		}
		p.removePrompt(prompt.ID)
		prompt.resp <- resp
		prompt.cancel()
	}
}

func (p *PromptHub) Respond(id, value string, err error) {
	p.mu.RLock()
	prompt := p.pending[id]
	if prompt == nil {
		p.mu.RUnlock()
		return
	}
	select {
	case <-p.done:
	case prompt.answer <- PromptResponse{ID: id, Value: value, Err: err}:
	default:
	}
	p.mu.RUnlock()
}

func (p *PromptHub) removePrompt(id string) {
	p.mu.Lock()
	delete(p.pending, id)
	p.mu.Unlock()
}

func (p *PromptHub) Prompt(ctx context.Context, timeout time.Duration, kind PromptKind, message string, options ...PromptOption) <-chan PromptResponse {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	prompt := &Prompt{
		Prompt: types.Prompt{
			ID:      fmt.Sprintf("%d-%d", time.Now().UnixNano(), p.ids.Add(1)),
			Kind:    kind,
			Message: message,
			Options: options,
		},
		hub:    p,
		resp:   make(chan PromptResponse, 1),
		answer: make(chan PromptResponse, 1),
		ctx:    ctx,
		cancel: cancel,
	}
	p.mu.Lock()
	p.pending[prompt.ID] = prompt
	p.mu.Unlock()
	select {
	case p.c <- prompt:
	case <-ctx.Done():
		p.removePrompt(prompt.ID)
		prompt.resp <- PromptResponse{ID: prompt.ID, Err: ctx.Err()}
		cancel()
		return prompt.resp
	case <-p.done:
		p.removePrompt(prompt.ID)
		prompt.resp <- PromptResponse{ID: prompt.ID, Err: context.Canceled}
		cancel()
		return prompt.resp
	}

	p.mu.RLock()
	for prompter := range p.prompters {
		go prompter.Prompt(*prompt)
	}
	p.mu.RUnlock()

	return prompt.resp
}
