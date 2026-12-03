// The job schedule presets (lib/schedule.js, docs/V4-GUI-AUDIT.md 3.7, Q8):
// each compiles to a calendar event the service accepts and reads back.
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { compileSchedule, parseSchedule, describeSchedule, describeManagedSchedule, emptySchedule } from '../src/lib/schedule.js'
import translations from '../src/i18n/translations.js'

const t = (k) => translations.en[k] ?? k
const s = (over) => ({ ...emptySchedule(), ...over })

test('each preset compiles to its calendar event and parses back', () => {
  const cases = [
    [s({ preset: 'daily', time: '02:30' }), '*-*-* 02:30'],
    [s({ preset: 'weekdays', time: '18:00' }), 'Mon..Fri *-*-* 18:00'],
    [s({ preset: 'weekly', day: 'Sat', time: '01:15' }), 'Sat *-*-* 01:15'],
    [s({ preset: 'hours', hours: 6 }), '*-*-* 0/6:00'],
    [s({ preset: 'startup' }), ''],
  ]
  for (const [sched, expr] of cases) {
    assert.equal(compileSchedule(sched), expr, sched.preset)
    if (expr) {
      const back = parseSchedule({ schedule: expr })
      assert.equal(back.preset, sched.preset)
      assert.equal(compileSchedule(back), expr, 'round trip ' + expr)
    }
  }
})

test('a bad time never reaches the service', () => {
  for (const time of ['', '2:00', '24:00', '12:60', 'noon']) {
    assert.throws(() => compileSchedule(s({ preset: 'daily', time })), /time/, time)
  }
})

test('older and foreign schedules', () => {
  assert.deepEqual(parseSchedule({ scheduleTime: '03:30' }).time, '03:30', 'an older job\'s daily HH:MM reads as daily')
  assert.equal(parseSchedule({ runAtStartup: true }).preset, 'startup')
  const custom = parseSchedule({ schedule: '*-*-01 03:00' })
  assert.equal(custom.preset, 'custom')
  assert.equal(compileSchedule(custom), '*-*-01 03:00', 'a custom expression is kept as it is')
  assert.equal(parseSchedule({ schedule: '*-*-* 0/5:00' }).preset, 'custom', 'a step no preset offers is custom')
})

test('schedules in words', () => {
  assert.equal(describeSchedule(t, { schedule: 'Mon..Fri *-*-* 02:00', runAtStartup: true }), 'Weekdays at 02:00 · and at startup')
  assert.equal(describeSchedule(t, { schedule: 'Sun *-*-* 01:00' }), 'Every Sunday at 01:00')
  assert.equal(describeSchedule(t, { scheduleTime: '02:00' }), 'Every day at 02:00')
  assert.equal(describeSchedule(t, { runAtStartup: true }), 'When the computer starts')
  assert.equal(describeManagedSchedule(t, { schedule: '' }), 'When your organization starts it')
  assert.equal(describeManagedSchedule(t, { schedule: '*-*-* 0/4:00' }), 'Every 4 hours')
})
