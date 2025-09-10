package ui

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png" // CORRECT: Import the standard PNG package
	"io"
	"log"
	"sync"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/widget"
)

// Path struct (Your working version)
type Path struct {
	ID      string          `json:"id"`
	OwnerID string          `json:"owner_id"`
	Points  []fyne.Position `json:"points"`
	Color   string          `json:"color"`
	Stroke  float32         `json:"stroke"`
}

// BoardWidget struct with the window reference added
type BoardWidget struct {
	widget.BaseWidget
	paths           []*Path
	mu              sync.RWMutex
	currentPath     *Path
	panX, panY      float32
	drawing         bool
	currentColor    string
	currentStroke   float32
	LocalClientID   string
	OnNewPath       func(p Path)
	OnClear         func()
	OnSave          func() []Path
	OnLoad          func(paths []Path)
	statusBar       *widget.Label
	// ADDED: A reference to the window for capturing images
	window          fyne.Window
}

// Ensure interface compliance
var _ fyne.Widget = (*BoardWidget)(nil)
var _ fyne.Draggable = (*BoardWidget)(nil)
var _ desktop.Mouseable = (*BoardWidget)(nil)

// NewBoardWidget creates and initializes a new whiteboard.
func NewBoardWidget() *BoardWidget {
	b := &BoardWidget{
		paths:         make([]*Path, 0),
		currentColor:  "black",
		currentStroke: 3.0,
		statusBar:     widget.NewLabel("Ready"),
	}
	b.ExtendBaseWidget(b)
	return b
}

// Generate unique ID for paths
func generateID() string {
	bytes := make([]byte, 8)
	rand.Read(bytes)
	return fmt.Sprintf("%x", bytes)
}

// ADDED: A function to set the window reference from app.go
func (b *BoardWidget) SetWindow(w fyne.Window) {
	b.window = w
}

func (b *BoardWidget) SetLocalClientID(id string) {
	b.LocalClientID = id
}

func (b *BoardWidget) GetAllPathsAsValues() []Path {
	b.mu.RLock()
	defer b.mu.RUnlock()
	paths := make([]Path, 0, len(b.paths))
	for _, pathPtr := range b.paths {
		if pathPtr != nil {
			paths = append(paths, *pathPtr)
		}
	}
	return paths
}

func (b *BoardWidget) clearPathsByOwner(ownerID string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if ownerID == "all" {
		b.paths = make([]*Path, 0)
	} else {
		filteredPaths := make([]*Path, 0)
		for _, path := range b.paths {
			if path.OwnerID != ownerID {
				filteredPaths = append(filteredPaths, path)
			}
		}
		b.paths = filteredPaths
	}
	b.Refresh()
}

// Thread-safe UI update methods
func (b *BoardWidget) AddRemotePath(p Path) {
	b.mu.Lock()
	pathCopy := p
	b.paths = append(b.paths, &pathCopy)
	b.mu.Unlock()
	b.Refresh()
}

func (b *BoardWidget) ClearRemote(ownerID string) {
	b.clearPathsByOwner(ownerID)
}

func (b *BoardWidget) SetStatus(text string) {
	// Fyne widgets are not safe to update from background goroutines directly.
	// For simplicity in this final version, we assume this is called
	// before the main network loop starts or from a UI callback.
	// A more robust solution would use a channel or fyne.CurrentApp().RunOnMain().
	b.statusBar.SetText(text)
}

// ClearPaths is called by a local UI button click
func (b *BoardWidget) ClearPaths() {
	if b.OnClear != nil {
		b.OnClear()
	}
}

// --- ADDED: THE FINAL, CORRECT EXPORT FUNCTION ---
func (b *BoardWidget) ExportToImage(writer fyne.URIWriteCloser) {
	log.Println("[UI] Capturing board content to image...")
	
	// Get the current size of the board widget
	size := b.Size()
	if size.Width == 0 || size.Height == 0 {
		b.SetStatus("Error: Board has no size")
		return
	}
	
	// Create an image with the board's dimensions
	img := image.NewRGBA(image.Rect(0, 0, int(size.Width), int(size.Height)))
	
	// Fill background with white
	for y := 0; y < int(size.Height); y++ {
		for x := 0; x < int(size.Width); x++ {
			img.Set(x, y, color.RGBA{255, 255, 255, 255}) // White background
		}
	}
	
	// Draw all paths onto the image
	b.mu.RLock()
	pathsToRender := make([]*Path, len(b.paths))
	copy(pathsToRender, b.paths)
	
	// Include current drawing path if actively drawing
	if b.drawing && b.currentPath != nil {
		pathsToRender = append(pathsToRender, b.currentPath)
	}
	b.mu.RUnlock()
	
	// Render each path
	for _, p := range pathsToRender {
		if p == nil || len(p.Points) < 2 {
			continue
		}
		
		// Determine path color
		var pathColor color.RGBA = color.RGBA{0, 0, 0, 255} // Black default
		switch p.Color {
		case "red":
			pathColor = color.RGBA{255, 0, 0, 255}
		case "blue":
			pathColor = color.RGBA{0, 0, 255, 255}
		case "green":
			pathColor = color.RGBA{0, 255, 0, 255}
		}
		
		// Draw path segments
		for i := 0; i < len(p.Points)-1; i++ {
			// Apply pan offset to points
			x1 := int(p.Points[i].X + b.panX)
			y1 := int(p.Points[i].Y + b.panY)
			x2 := int(p.Points[i+1].X + b.panX)
			y2 := int(p.Points[i+1].Y + b.panY)
			
			// Draw line using Bresenham's algorithm with stroke width
			drawThickLine(img, x1, y1, x2, y2, pathColor, int(p.Stroke))
		}
	}
	
	// Encode to PNG
	if err := png.Encode(writer, img); err != nil {
		log.Printf("Failed to encode PNG: %v", err)
		b.SetStatus("Error: Failed to save image")
	} else {
		log.Printf("Successfully exported image (%dx%d)", int(size.Width), int(size.Height))
		b.SetStatus("Image exported successfully!")
	}
}

// Helper function to draw thick lines
func drawThickLine(img *image.RGBA, x1, y1, x2, y2 int, col color.RGBA, thickness int) {
	// Simple thick line drawing - draw multiple parallel lines
	halfThickness := thickness / 2
	
	// Bresenham's line algorithm for the center line
	dx := abs(x2 - x1)
	dy := abs(y2 - y1)
	
	var sx, sy int
	if x1 < x2 {
		sx = 1
	} else {
		sx = -1
	}
	if y1 < y2 {
		sy = 1
	} else {
		sy = -1
	}
	
	err := dx - dy
	x, y := x1, y1
	
	for {
		// Draw thick point at current position
		for offsetX := -halfThickness; offsetX <= halfThickness; offsetX++ {
			for offsetY := -halfThickness; offsetY <= halfThickness; offsetY++ {
				px, py := x+offsetX, y+offsetY
				if px >= 0 && py >= 0 && px < img.Bounds().Max.X && py < img.Bounds().Max.Y {
					// Simple circular brush
					if offsetX*offsetX+offsetY*offsetY <= halfThickness*halfThickness {
						img.Set(px, py, col)
					}
				}
			}
		}
		
		if x == x2 && y == y2 {
			break
		}
		
		e2 := 2 * err
		if e2 > -dy {
			err -= dy
			x += sx
		}
		if e2 < dx {
			err += dx
			y += sy
		}
	}
}

// Helper function for absolute value
func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}
func (b *BoardWidget) SaveToFile(writer fyne.URIWriteCloser) {
	if b.OnSave == nil { b.SetStatus("Save not available"); return }
	pathsToSave := b.OnSave()
	jsonData, err := json.MarshalIndent(pathsToSave, "", "  ")
	if err != nil { b.SetStatus("Error saving file"); return }
	if _, err := writer.Write(jsonData); err != nil {
		b.SetStatus("Error writing file")
	} else {
		b.SetStatus(fmt.Sprintf("Saved %d drawings", len(pathsToSave)))
	}
}

func (b *BoardWidget) LoadFromFile(reader fyne.URIReadCloser) {
	if b.OnLoad == nil { b.SetStatus("Load not available"); return }
	b.SetStatus("Loading file...")
	jsonData, err := io.ReadAll(reader)
	if err != nil { b.SetStatus("Error reading file"); return }
	var loadedPaths []Path
	if err := json.Unmarshal(jsonData, &loadedPaths); err != nil {
		b.SetStatus("Error: Invalid file format"); return
	}
	b.mu.Lock()
	b.paths = make([]*Path, 0, len(loadedPaths))
	for _, path := range loadedPaths {
		pathCopy := path
		b.paths = append(b.paths, &pathCopy)
	}
	b.mu.Unlock()
	b.Refresh()
	b.SetStatus(fmt.Sprintf("Loaded %d drawings", len(loadedPaths)))
	if b.OnLoad != nil {
		b.OnLoad(loadedPaths)
	}
}

func colorToString(c color.Color) string {
	r, g, b, _ := c.RGBA(); if r == 65535 && g == 0 && b == 0 { return "red"
	} else if r == 0 && g == 0 && b == 65535 { return "blue"
	} else if r == 0 && g == 65535 && b == 0 { return "green"
	}
	return "black"
}

func (b *BoardWidget) SetColor(c color.Color) { b.currentColor = colorToString(c) }
func (b *BoardWidget) SetStroke(s float32) { b.currentStroke = s }

func (b *BoardWidget) MouseDown(e *desktop.MouseEvent) {
	if e.Button == desktop.MouseButtonPrimary {
		b.drawing = true
		adjustedPos := fyne.NewPos(e.Position.X-b.panX, e.Position.Y-b.panY)
		b.currentPath = &Path{
			ID: generateID(), OwnerID: b.LocalClientID, Points: []fyne.Position{adjustedPos},
			Color: b.currentColor, Stroke: b.currentStroke,
		}
		b.Refresh()
	}
}

func (b *BoardWidget) MouseUp(e *desktop.MouseEvent) {
	if e.Button == desktop.MouseButtonPrimary && b.drawing {
		b.drawing = false
		if b.currentPath != nil && len(b.currentPath.Points) > 1 {
			if b.OnNewPath != nil {
				b.OnNewPath(*b.currentPath)
			}
		}
		b.currentPath = nil
		b.Refresh()
	}
}

func (b *BoardWidget) Dragged(e *fyne.DragEvent) {
	if b.drawing && b.currentPath != nil {
		adjustedPos := fyne.NewPos(e.Position.X-b.panX, e.Position.Y-b.panY)
		b.currentPath.Points = append(b.currentPath.Points, adjustedPos)
		b.Refresh()
	} else if !b.drawing {
		b.panX += e.Dragged.DX
		b.panY += e.Dragged.DY
		b.Refresh()
	}
}

func (b *BoardWidget) CreateRenderer() fyne.WidgetRenderer {
	r := &boardWidgetRenderer{board: b}
	r.background = canvas.NewRectangle(color.White)
	return r
}

type boardWidgetRenderer struct {
	board      *BoardWidget
	background *canvas.Rectangle
}

func (r *boardWidgetRenderer) Objects() []fyne.CanvasObject {
    r.board.mu.RLock()
    defer r.board.mu.RUnlock()
    objects := []fyne.CanvasObject{r.background}
    pathsToRender := make([]*Path, len(r.board.paths))
    copy(pathsToRender, r.board.paths)
    if r.board.drawing && r.board.currentPath != nil {
        pathsToRender = append(pathsToRender, r.board.currentPath)
    }
    for _, p := range pathsToRender {
        if p == nil { continue }
        var pathColor color.Color = color.Black
        if p.Color == "red" { pathColor = color.RGBA{R: 255, A: 255}
        } else if p.Color == "blue" { pathColor = color.RGBA{B: 255, A: 255}
        } else if p.Color == "green" { pathColor = color.RGBA{G: 255, A: 255} }
        if len(p.Points) > 1 {
            for i := 0; i < len(p.Points)-1; i++ {
                segment := canvas.NewLine(pathColor)
                segment.StrokeWidth = p.Stroke
                segment.Position1 = fyne.NewPos(p.Points[i].X+r.board.panX, p.Points[i].Y+r.board.panY)
                segment.Position2 = fyne.NewPos(p.Points[i+1].X+r.board.panX, p.Points[i+1].Y+r.board.panY)
                objects = append(objects, segment)
            }
        }
    }
    return objects
}

func (r *boardWidgetRenderer) Refresh() { canvas.Refresh(r.board) }
func (b *BoardWidget) MouseIn(*desktop.MouseEvent) {}
func (b *BoardWidget) MouseOut() {}
func (b *BoardWidget) MouseMoved(*desktop.MouseEvent) {}
func (b *BoardWidget) DragEnd() {}
func (r *boardWidgetRenderer) Destroy() {}
func (r *boardWidgetRenderer) Layout(size fyne.Size) { r.background.Resize(size) }
func (r *boardWidgetRenderer) MinSize() fyne.Size { return fyne.NewSize(300, 300) }
func (b *BoardWidget) Scrolled(e *fyne.ScrollEvent) { b.panX += e.Scrolled.DX; b.panY += e.Scrolled.DY; b.Refresh() }