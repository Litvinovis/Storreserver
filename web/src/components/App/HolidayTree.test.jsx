import { isHolidayTreeSeason } from './HolidayTree'
import { displayVersion } from 'utils/version'

test.each([
  [2026, 11, 19, false],
  [2026, 11, 20, true],
  [2026, 11, 31, true],
  [2027, 0, 1, true],
  [2027, 0, 15, true],
  [2027, 0, 16, false],
])('holiday tree visibility on %s/%s/%s', (year, month, day, visible) => {
  expect(isHolidayTreeSeason(new Date(year, month, day, 12))).toBe(visible)
})

test('release version is shown with the v. prefix', () => {
  expect(displayVersion('Storreserver.5')).toBe('v.5')
  expect(displayVersion('Storreserver.6.1')).toBe('v.6.1')
})
