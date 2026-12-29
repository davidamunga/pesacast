import { execFileSync } from "node:child_process"
import { existsSync } from "node:fs"
import path from "node:path"

export const root = path.resolve(import.meta.dirname, "../..")
export const binary = path.join(root, "bin", process.platform === "win32" ? "test-server.exe" : "test-server")

export default function build() {
  if (!existsSync(path.join(root, "ui/dist/app/index.html"))) throw new Error("Build the pages first: pnpm --filter pesacast-server build:ui")
  execFileSync("go", ["build", "-o", binary, "./cmd/pesacast-server"], { cwd: root, stdio: "inherit" })
}
