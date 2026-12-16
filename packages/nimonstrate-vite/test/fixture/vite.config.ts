import { defineConfig } from 'vite'
import nimonstrate from '../../dist/plugin.js'

const items = [{ name: 'Tea' }, { name: 'Coffee' }]

export default defineConfig({
  plugins: [
    nimonstrate(),
    {
      name: 'items',
      configureServer(server) {
        server.middlewares.use('/api/items', (req, res) => {
          const chunks: Buffer[] = []
          req.on('data', (chunk) => chunks.push(chunk))
          req.on('end', () => {
            res.setHeader('Content-Type', 'application/json')
            if (req.method === 'POST') {
              res.statusCode = 201
              res.end(JSON.stringify({ ...JSON.parse(Buffer.concat(chunks).toString()), id: items.length + 1 }))
              return
            }
            res.end(JSON.stringify(items))
          })
        })
      },
    },
  ],
})
