const side = 192 // four times what is shown, for sharp screens
const most = 20 << 20 // bytes

/** Makes a picture small and square, as the base64 of a PNG. What is around it is see-through. */
export async function smallPicture(file: File) {
  const picture = file.size > most ? undefined : await createImageBitmap(file).catch(() => undefined)
  if (!picture) throw new Error("This picture can’t be used. Try another PNG or JPEG.")
  const canvas = document.createElement("canvas")
  canvas.width = canvas.height = side
  const draw = canvas.getContext("2d")!
  const scale = side / Math.max(picture.width, picture.height)
  const [w, h] = [picture.width * scale, picture.height * scale]
  draw.imageSmoothingQuality = "high"
  draw.drawImage(picture, (side - w) / 2, (side - h) / 2, w, h)
  picture.close()
  return canvas.toDataURL("image/png").split(",")[1]!
}
