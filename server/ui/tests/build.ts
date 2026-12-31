import { execFileSync } from "node:child_process"
import { existsSync } from "node:fs"
import path from "node:path"

export const root = path.resolve(import.meta.dirname, "../..")
export const binary = path.join(root, "bin", process.platform === "win32" ? "test-server.exe" : "test-server")
export const keyFile = path.join(root, "bin/test-key.pem")
export const certFile = path.join(root, "bin/test-cert.pem")

export default function build() {
  const built = !!process.env.PESACAST_TEST_SERVER_BUILT
  if (!built && !existsSync(path.join(root, "ui/dist/app/index.html"))) throw new Error("Build the pages first: pnpm --filter pesacast-server build:ui")
  // CI builds it once for all browsers.
  if (!built) execFileSync("go", ["build", "-o", binary, "./cmd/pesacast-server"], { cwd: root, stdio: "inherit" })
  execFileSync("openssl", ["req", "-x509", "-newkey", "rsa:2048", "-nodes", "-days", "2", "-subj", "/CN=127.0.0.1", "-keyout", keyFile, "-out", certFile], { stdio: "ignore" })
}
