import { useState } from 'react'
import axios from 'axios'
import { Button, Dialog, DialogActions, DialogTitle } from '@material-ui/core'
import { useTranslation } from 'react-i18next'
import { useQuery, useQueryClient } from 'react-query'
import { torrentsHost } from 'utils/Hosts'
import { OFFLINE_LIBRARY_QUERY } from 'utils/offline'

const post = (hash, action, index) => axios.post(torrentsHost(), { hash, action, index }).then(({ data }) => data)

export const useOfflineFiles = (hash, enabled) =>
  useQuery(['offline-files', hash], () => post(hash, 'offline_files'), {
    enabled,
    refetchInterval: data => (data && Object.values(data).some(file => file.state === 'downloading') ? 1500 : false),
  }).data

export default function OfflineFileButton({ hash, id, status, enabled }) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [confirmRemove, setConfirmRemove] = useState(false)

  if (!enabled) return null

  const ready = status?.state === 'ready'
  const downloading = status?.state === 'downloading'
  const percent = status?.size ? Math.floor((100 * status.loaded) / status.size) : 0

  const submit = async () => {
    setConfirmRemove(false)
    setError('')
    setBusy(true)
    try {
      const data = await post(hash, ready || downloading ? 'offline_file_remove' : 'offline_file', id)
      await queryClient.cancelQueries(['offline-files', hash])
      queryClient.setQueryData(['offline-files', hash], data)
      queryClient.invalidateQueries(['offline-files', hash])
      queryClient.invalidateQueries(OFFLINE_LIBRARY_QUERY)
    } catch (err) {
      setError(err?.response?.data?.error || err.message)
    } finally {
      setBusy(false)
    }
  }

  const title = ready
    ? t('OfflineRemove', 'Delete from disk')
    : downloading
    ? t('OfflineFileCancel', 'Cancel offline download')
    : t('OfflineFileDownload', 'Download offline')
  const message = error || status?.error

  return (
    <>
      {ready && <span>{t('OfflineFileReady', 'On disk')}</span>}
      <Button
        size='small'
        variant='outlined'
        color='secondary'
        disabled={busy}
        onClick={ready ? () => setConfirmRemove(true) : submit}
        title={title}
      >
        {downloading ? `${percent}% · ${t('Cancel')}` : title}
      </Button>
      {confirmRemove && (
        <Dialog open onClose={() => setConfirmRemove(false)}>
          <DialogTitle>{t('OfflineFileRemoveConfirm', 'Delete this offline file?')}</DialogTitle>
          <DialogActions>
            <Button onClick={() => setConfirmRemove(false)}>{t('Cancel')}</Button>
            <Button onClick={submit} color='secondary'>
              {t('OK')}
            </Button>
          </DialogActions>
        </Dialog>
      )}
      {message && <span role='alert'>{message}</span>}
    </>
  )
}
