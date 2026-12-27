// Wait until our process is owned by the Windows debug job.
import { once } from 'node:events'
const [signal] = await Promise.race([
  once(process.stdin, 'data'),
  once(process.stdin, 'end')
])
if (signal?.toString() !== '1') process.exit(1)
const { createServer } = await import('vite')
const vite = await createServer({ clearScreen: false, logLevel: 'warn' })
await vite.listen()
console.log('NETDOCK_VITE_READY')
