package lens

import "image"

type pixel struct {
	color linear
	view  Weights
}

func weave(images []image.Image, grid lattice, x, y int) pixel {
	result := pixel{view: coverage(grid, x, y, 0)}
	for index, img := range images {
		if result.view[index] == 0 {
			continue
		}
		plus(&result.color, into(img.At(x, y)), result.view[index])
	}
	return result
}
