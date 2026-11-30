import { useState } from 'react'
import ReactDOM from 'react-dom'
import { act, Simulate } from 'react-dom/test-utils'
import axios from 'axios'
import { QueryClient, QueryClientProvider } from 'react-query'
import { ThemeProvider } from 'styled-components'
import { themeColors } from 'style/colors'
import TorrentList from 'components/TorrentList'
import { OFFLINE_LIBRARY_QUERY, ON_DISK } from 'utils/offline'

import Sidebar from './Sidebar'
import PWAFooter from './PWAFooter'

jest.mock('axios')
jest.mock('utils/Utils', () => ({ humanizeSize: size => String(size) }))
jest.mock('react-i18next', () => ({
  useTranslation: () => ({ t: key => key }),
}))
jest.mock('components/Add', () => () => null)
jest.mock('components/Search', () => () => null)
jest.mock('components/Settings', () => () => null)
jest.mock('components/About', () => () => null)
jest.mock('components/CloseServer', () => () => null)
jest.mock('components/OfflineToolbar', () => () => null)
jest.mock('components/TorrentCard', () => ({ torrent }) => <article>{torrent.title}</article>)

const torrents = [
  { hash: 'movie', title: 'Saved movie', offline_state: 'ready' },
  { hash: 'series', title: 'Partially saved series' },
  { hash: 'stream', title: 'Streaming only' },
  { hash: 'pending', title: 'Downloading only', offline_state: 'downloading' },
]

function TestMenu({ footer }) {
  const [view, setView] = useState('all')
  return (
    <>
      {footer ? (
        <PWAFooter
          showOnDisk={view === ON_DISK}
          onShowOnDisk={() => setView(ON_DISK)}
          onBackToList={() => setView('all')}
        />
      ) : (
        <Sidebar isDrawerOpen showOnDisk={view === ON_DISK} setGlobalFilterCategory={setView} />
      )}
      <TorrentList sortCategory={view} torrents={torrents} sortABC />
    </>
  )
}

const visibleCards = () => Array.from(container.querySelectorAll('article')).map(card => card.textContent)
const menuItem = name => Array.from(container.querySelectorAll('[role="button"]')).find(item => item.textContent === name)

let container
let client

beforeEach(() => {
  container = document.createElement('div')
  document.body.appendChild(container)
  client = new QueryClient()
  axios.post.mockReset()
  axios.post.mockResolvedValue({ data: [] })
})

afterEach(() => {
  act(() => {
    ReactDOM.unmountComponentAtNode(container)
  })
  client.clear()
  container.remove()
})

function render(menu) {
  act(() => {
    ReactDOM.render(
      <QueryClientProvider client={client}>
        <ThemeProvider theme={themeColors.light}>{menu}</ThemeProvider>
      </QueryClientProvider>,
      container,
    )
  })
  return Array.from(container.querySelectorAll('[role="button"]'))
}

test.each([false, true])('shows the saved torrent cards inline (PWA footer: %s)', async footer => {
  axios.post.mockResolvedValue({ data: [
    { hash: 'movie', index: 1, whole: true },
    { hash: 'series', index: 2, whole: false },
    { hash: 'series', index: 3, whole: false },
  ] })
  const items = render(<TestMenu footer={footer} />)
  const names = items.map(item => item.textContent)
  const index = names.indexOf('OfflineLibrary')
  if (!footer) expect(names.slice(index - 1, index + 2)).toEqual(['RemoveAll', 'OfflineLibrary', 'All'])
  expect(visibleCards()).toHaveLength(4)
  expect(axios.post).not.toHaveBeenCalled()

  await act(async () => Simulate.click(items[index]))
  expect(document.querySelector('[role="dialog"]')).toBeNull()
  expect(menuItem('OfflineLibrary').getAttribute('aria-current')).toBe('page')
  expect(visibleCards()).toEqual(['Partially saved series', 'Saved movie'])
  expect(axios.post).toHaveBeenCalledWith(expect.stringContaining('/torrents'), { action: 'offline_library' })

  const search = container.querySelector('#torrent-search')
  search.value = 'series'
  act(() => Simulate.change(search))
  expect(visibleCards()).toEqual(['Partially saved series'])
  search.value = ''
  act(() => Simulate.change(search))

  await act(async () => {
    client.setQueryData(OFFLINE_LIBRARY_QUERY, [])
  })
  expect(visibleCards()).toEqual([])
  expect(container.querySelector('[role="status"]').textContent).toBe('OfflineLibraryEmpty')

  act(() => Simulate.click(menuItem(footer ? 'Torrents' : 'All')))
  expect(visibleCards()).toHaveLength(4)
})
