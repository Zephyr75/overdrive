package core

import (
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"

	"github.com/Zephyr75/overdrive/renderer"
	"github.com/Zephyr75/overdrive/settings"
)

// Frames captured off the swapchain and written to PNGs: one for a
// screenshot, a numbered run of them for a video
type screenshot struct {
	// The file, or for a run a directory that gets frame_0000.png onwards
	path string
	// The first frame to capture and the last, the same one for a screenshot.
	// Physics and the shadow allocator both need a few frames to settle, so
	// capturing frame 0 would photograph a scene mid-fall
	frame, last int
	// A run rather than a screenshot, its files numbered from frame
	sequence bool
	buffer   renderer.BufferHandle
	// The frame whose copy record queued, for write to name its file
	recorded int
	taken    bool
}

// Records the copy out of this frame's swapchain image, if this is a frame to capture
func (shot *screenshot) record(backend renderer.Backend, frame renderer.Frame, n int) bool {
	if shot == nil || shot.taken || n < shot.frame || n > shot.last {
		return false
	}
	shot.recorded = n
	width, height := settings.Current.Window.Width, settings.Current.Window.Height
	if shot.buffer == 0 {
		shot.buffer, _ = backend.CreateBuffer(renderer.BufferSpec{
			Name: "screenshot", Size: uint64(width * height * 4),
			Usage: renderer.BufferCopyDst, Location: renderer.LocationHost,
		})
	}
	frame.Copy(renderer.CopySpec{
		SrcImage: renderer.BackbufferImage, DstBuffer: shot.buffer,
		Extent: [3]int{width, height, 1}, Aspect: renderer.AspectColor,
	})
	return true
}

// Reads the captured buffer back and writes it as a PNG, after the frame that
// recorded the copy has been submitted
func (shot *screenshot) write(backend renderer.Backend) error {
	width, height := settings.Current.Window.Width, settings.Current.Window.Height
	pixels := backend.ReadBuffer(shot.buffer)
	if len(pixels) < width*height*4 {
		return fmt.Errorf("screenshot: read %d bytes, wanted %d", len(pixels), width*height*4)
	}
	// A run ends with its last frame, a screenshot with its only one
	shot.taken = shot.recorded == shot.last

	// The swapchain is BGRA8; PNG wants RGBA
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for i := 0; i < width*height; i++ {
		img.Pix[i*4+0] = pixels[i*4+2]
		img.Pix[i*4+1] = pixels[i*4+1]
		img.Pix[i*4+2] = pixels[i*4+0]
		img.Pix[i*4+3] = 255
	}

	path := shot.path
	if shot.sequence {
		path = filepath.Join(shot.path, fmt.Sprintf("frame_%04d.png", shot.recorded-shot.frame))
	}
	file, err := os.Create(path)
	if err != nil {
		return err
	}
	defer file.Close()
	return png.Encode(file, img)
}
