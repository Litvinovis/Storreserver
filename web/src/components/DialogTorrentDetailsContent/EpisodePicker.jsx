import { useState } from 'react'
import axios from 'axios'
import { Button, Checkbox, FormControlLabel, Switch } from '@material-ui/core'
import { useQuery, useQueryClient } from 'react-query'
import { useTranslation } from 'react-i18next'
import ptt from 'parse-torrent-title'
import { torrentsHost } from 'utils/Hosts'

const post = body => axios.post(torrentsHost(), body).then(({ data }) => data)

export default function EpisodePicker({ hash, files, season, offlineFiles }) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const [expanded, setExpanded] = useState(false)
  const [selected, setSelected] = useState([])
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const { data: auto } = useQuery(['offline-auto-next', hash], () => post({ action: 'offline_auto_next', hash }))
  const eligible = files.filter(({ id, path }) => {
    const state = offlineFiles?.[id]?.state
    return (!season || ptt.parse(path).season === season) && state !== 'ready' && state !== 'downloading'
  })
  const ids = eligible.filter(({ id }) => selected.includes(id)).map(({ id }) => id)

  const run = async (action, payload) => {
    setError('')
    setBusy(true)
    try {
      const data = await post({ action, hash, ...payload })
      if (action === 'offline_auto_next_set') {
        queryClient.setQueryData(['offline-auto-next', hash], data)
      } else {
        queryClient.setQueryData(['offline-files', hash], data.files)
        queryClient.invalidateQueries(['offline-files', hash])
        setSelected([])
        setError(Object.values(data.errors).join(' · '))
      }
    } catch (err) {
      setError(err?.response?.data?.error || err.message)
    } finally {
      setBusy(false)
    }
  }

  return (
    <div style={{ marginBottom: 16 }}>
      <FormControlLabel
        control={
          <Switch
            checked={!!auto?.enabled}
            disabled={busy || !auto}
            onChange={event => run('offline_auto_next_set', { enable: event.target.checked })}
          />
        }
        label={t('OfflineAutoNext', 'Download next episode automatically')}
      />
      <Button onClick={() => setExpanded(!expanded)} size='small' variant='outlined'>
        {t('OfflinePickEpisodes', 'Select episodes')}
      </Button>
      {expanded && (
        <div style={{ marginTop: 8 }}>
          <Button onClick={() => setSelected(eligible.map(({ id }) => id))} size='small'>
            {season ? t('OfflinePickSeason', 'Select the whole season') : t('OfflinePickAll', 'Select all episodes')}
          </Button>
          {eligible.map(({ id, path }) => (
            <div key={id}>
              <FormControlLabel
                control={
                  <Checkbox
                    checked={selected.includes(id)}
                    onChange={({ target }) =>
                      setSelected(current =>
                        target.checked ? [...current, id] : current.filter(value => value !== id),
                      )
                    }
                  />
                }
                label={path.split(/[\\/]/).pop()}
              />
            </div>
          ))}
          <Button
            disabled={busy || !ids.length}
            onClick={() => run('offline_files_download', { indices: ids })}
            size='small'
            variant='contained'
            color='secondary'
          >
            {t('OfflineDownloadSelected', 'Download selected')} ({ids.length})
          </Button>
        </div>
      )}
      {error && <div role='alert'>{error}</div>}
    </div>
  )
}
