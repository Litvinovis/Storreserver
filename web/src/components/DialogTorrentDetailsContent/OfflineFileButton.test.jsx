import ReactDOM from 'react-dom'
import { act, Simulate } from 'react-dom/test-utils'
import axios from 'axios'
import { QueryClient, QueryClientProvider } from 'react-query'
import { ThemeProvider } from 'styled-components'
import { themeColors } from 'style/colors'

import OfflineControls from '../TorrentCard/OfflineControls'
import OfflineFileButton from './OfflineFileButton'

jest.mock('axios')
jest.mock('react-i18next', () => ({
  useTranslation: () => ({ t: key => key }),
}))

let container
let client

const render = component =>
  act(() => {
    ReactDOM.render(
      <QueryClientProvider client={client}>
        <ThemeProvider theme={themeColors.light}>{component}</ThemeProvider>
      </QueryClientProvider>,
      container,
    )
  })

const deleteButton = () =>
  Array.from(container.querySelectorAll('button')).find(button => button.textContent === 'OfflineRemove')

beforeEach(() => {
  client = new QueryClient()
  container = document.createElement('div')
  document.body.appendChild(container)
  axios.post.mockReset()
  axios.post.mockResolvedValue({ data: {} })
})

afterEach(() => {
  act(() => {
    ReactDOM.unmountComponentAtNode(container)
  })
  container.remove()
  client.clear()
})

test.each([undefined, 'downloading', 'paused', 'error', 'ready'])(
  'disk deletion is available only for a finished episode or torrent, state %s',
  state => {
    render(<OfflineFileButton hash='hash-a' id={2} status={state && { state }} enabled />)
    expect(Boolean(deleteButton())).toBe(state === 'ready')
    render(<OfflineControls hash='hash-a' offlineState={state} />)
    expect(Boolean(deleteButton())).toBe(state === 'ready')
  },
)

test('episode deletion targets its own file and requires confirmation', async () => {
  render(<OfflineFileButton hash='hash-a' id={2} status={{ state: 'ready' }} enabled />)
  act(() => Simulate.click(deleteButton()))
  expect(axios.post).not.toHaveBeenCalled()
  const confirm = Array.from(document.querySelectorAll('[role="dialog"] button')).find(
    button => button.textContent === 'OK',
  )
  await act(async () => Simulate.click(confirm))
  expect(axios.post).toHaveBeenCalledWith(expect.stringContaining('/torrents'), {
    action: 'offline_file_remove',
    hash: 'hash-a',
    index: 2,
  })
})

test('torrent deletion removes the offline copy and keeps the torrent entry', async () => {
  render(<OfflineControls hash='hash-a' offlineState='ready' />)
  act(() => Simulate.click(deleteButton()))
  expect(axios.post).not.toHaveBeenCalled()
  const confirm = Array.from(document.querySelectorAll('[role="dialog"] button')).find(
    button => button.textContent === 'OK',
  )
  await act(async () => Simulate.click(confirm))
  expect(axios.post).toHaveBeenCalledWith(expect.stringContaining('/torrents'), {
    action: 'offline',
    enable: false,
    hash: 'hash-a',
  })
})
