import ReactDOM from 'react-dom'
import { act, Simulate } from 'react-dom/test-utils'
import axios from 'axios'
import { QueryClient, QueryClientProvider } from 'react-query'
import { ThemeProvider } from 'styled-components'
import { themeColors } from 'style/colors'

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

test('the sidebar opens the offline library from between Remove All and All', async () => {
  const items = render(<Sidebar isDrawerOpen setGlobalFilterCategory={() => {}} />)
  const names = items.map(item => item.textContent)
  const index = names.indexOf('OfflineLibrary')
  expect(names.slice(index - 1, index + 2)).toEqual(['RemoveAll', 'OfflineLibrary', 'All'])
  expect(axios.post).not.toHaveBeenCalled()
  await act(async () => Simulate.click(items[index]))
  expect(document.querySelector('[role="dialog"]').textContent).toContain('OfflineLibrary')
  expect(axios.post).toHaveBeenCalledWith(expect.stringContaining('/torrents'), { action: 'offline_library' })
})

test('the installed web app can open the library from its bottom menu', async () => {
  const items = render(<PWAFooter onBackToList={() => {}} />)
  const library = items.find(item => item.textContent === 'OfflineLibrary')
  expect(library).toBeDefined()
  await act(async () => Simulate.click(library))
  expect(document.querySelector('[role="dialog"]').textContent).toContain('OfflineLibrary')
})
