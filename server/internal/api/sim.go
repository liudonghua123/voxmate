package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/voxmate/voxmate/server/internal/auth"
	"github.com/voxmate/voxmate/server/internal/simulator"
)

// ---------- virtual firmware simulator ----------

func (a *API) listSimulators(c *gin.Context) {
	if a.Sim == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "simulator disabled"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"devices": a.Sim.List(auth.TenantID(c))})
}

func (a *API) createSimulator(c *gin.Context) {
	if a.Sim == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "simulator disabled"})
		return
	}
	var in struct {
		Label    string `json:"label"`
		Board    string `json:"board"`
		Firmware string `json:"firmware"`
	}
	_ = c.ShouldBindJSON(&in)
	d, err := a.Sim.Create(auth.TenantID(c), in.Label, in.Board, in.Firmware)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusCreated, d.Snapshot())
}

func (a *API) getSimulator(c *gin.Context) {
	if a.Sim == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "simulator disabled"})
		return
	}
	d, ok := a.Sim.Get(auth.TenantID(c), c.Param("id"))
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "virtual device not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"device": d.Snapshot(), "events": d.Events(100)})
}

// streamSimulator serves an SSE stream of live firmware telemetry.
func (a *API) streamSimulator(c *gin.Context) {
	if a.Sim == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "simulator disabled"})
		return
	}
	tid := auth.TenantID(c)
	id := c.Param("id")
	ch, unsub, err := a.Sim.Subscribe(tid, id)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}
	defer unsub()
	d, ok := a.Sim.Get(tid, id)
	if !ok {
		return
	}

	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-cache")
	c.Header("Connection", "keep-alive")
	c.Header("X-Accel-Buffering", "no")
	flusher, ok := c.Writer.(http.Flusher)
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "streaming unsupported"})
		return
	}
	write := func(ev simulator.Event) bool {
		b, _ := json.Marshal(ev)
		if _, err := fmt.Fprintf(c.Writer, "data: %s\n\n", b); err != nil {
			return false
		}
		flusher.Flush()
		return true
	}
	// Replay recent events so the console has context immediately.
	for _, ev := range d.Events(30) {
		if !write(ev) {
			return
		}
	}
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-c.Request.Context().Done():
			return
		case ev, ok := <-ch:
			if !ok {
				return
			}
			if !write(ev) {
				return
			}
		case <-ticker.C:
			if _, err := fmt.Fprint(c.Writer, ": keepalive\n\n"); err != nil {
				return
			}
			flusher.Flush()
		}
	}
}

func (a *API) commandSimulator(c *gin.Context) {
	if a.Sim == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "simulator disabled"})
		return
	}
	var in struct {
		Command string `json:"command" binding:"required"`
		Text    string `json:"text"`
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if err := a.Sim.Command(auth.TenantID(c), c.Param("id"), in.Command, in.Text); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	d, ok := a.Sim.Get(auth.TenantID(c), c.Param("id"))
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "virtual device not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"device": d.Snapshot()})
}

func (a *API) deleteSimulator(c *gin.Context) {
	if a.Sim == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "simulator disabled"})
		return
	}
	if !a.Sim.Remove(auth.TenantID(c), c.Param("id")) {
		c.JSON(http.StatusNotFound, gin.H{"error": "virtual device not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}
