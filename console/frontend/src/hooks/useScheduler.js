import { useState, useEffect, useCallback } from 'react'
import { GetScheduledJobs, GetManagedJobs, GetRecentRuns } from '../lib/bindings'
import { HISTORY_DAYS, runsToHistory } from '../lib/history'

// The jobs and the history. Local jobs (this computer's) and, on a managed
// machine, the organization's, read every 30 s: a run moves a job's next and
// last run, and a check-in can change the organization's set. The history is
// the service's runs (lib/history.js), every 10 s, to follow running ones.
export default function useScheduler(managed) {
  const [scheduledJobs, setScheduledJobs] = useState([])
  const [managedJobs, setManagedJobs] = useState([])
  const [jobHistory, setJobHistory] = useState([])

  const reloadJobs = useCallback(async () => {
    try {
      if (GetScheduledJobs) setScheduledJobs((await GetScheduledJobs()) || [])
      if (GetManagedJobs) setManagedJobs(managed ? ((await GetManagedJobs()) || []) : [])
    } catch (err) {
      console.error('Failed to load jobs:', err)
    }
  }, [managed])

  useEffect(() => {
    const loadHistory = async () => {
      try {
        if (GetRecentRuns) setJobHistory(runsToHistory(await GetRecentRuns(HISTORY_DAYS)))
      } catch (err) {
        console.error('Failed to refresh job history:', err)
      }
    }
    reloadJobs()
    loadHistory()
    let tick = 0
    const id = setInterval(() => {
      loadHistory()
      tick = (tick + 1) % 3
      if (tick === 0) reloadJobs()
    }, 10000)
    return () => clearInterval(id)
  }, [reloadJobs])

  return { scheduledJobs, setScheduledJobs, managedJobs, reloadJobs, jobHistory, setJobHistory }
}
