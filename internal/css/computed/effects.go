package computed

func init() {
	register(computeImages, "mask-image")
	register(computePositions, "mask-position")
	register(computeBackgroundSize, "mask-size")
}
