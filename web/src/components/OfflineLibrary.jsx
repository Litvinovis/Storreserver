import { useState } from 'react'
import axios from 'axios'
import { Button, Dialog, DialogTitle, DialogContent, DialogActions, ListItem, ListItemIcon, ListItemText, Typography } from '@material-ui/core'
import StorageIcon from '@material-ui/icons/Storage'
import { useQuery, useQueryClient } from 'react-query'
import { useTranslation } from 'react-i18next'
import { StyledMenuButtonWrapper } from 'style/CustomMaterialUiStyles'
import { streamHost, torrentsHost } from 'utils/Hosts'
import { humanizeSize } from 'utils/Utils'

const post = body => axios.post(torrentsHost(), body).then(({ data }) => data)

export default function OfflineLibrary({ disabled, inFooter = false }) {
  const { t } = useTranslation()
  const client = useQueryClient()
  const [open, setOpen] = useState(false)
  const [deleting, setDeleting] = useState(null)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const { data, isLoading, isError } = useQuery('offline-library', () => post({ action: 'offline_library' }), {
    enabled: open,
    refetchInterval: open ? 5000 : false,
  })
  const groups = new Map()
  ;[...(data || [])]
    .sort((a, b) => a.title.localeCompare(b.title) || a.index - b.index)
    .forEach(file => {
      const group = groups.get(file.hash) || []
      group.push(file)
      groups.set(file.hash, group)
    })

  const remove = async () => {
    setBusy(true)
    setError('')
    try {
      const { hash, index, whole } = deleting
      await post(whole ? { action: 'offline', enable: false, hash } : { action: 'offline_file_remove', hash, index })
      setDeleting(null)
      client.invalidateQueries('offline-library')
      client.invalidateQueries('torrents')
      client.invalidateQueries(['offline-files', hash])
    } catch (err) {
      setError(err?.response?.data?.error || err.message)
      setDeleting(null)
    } finally {
      setBusy(false)
    }
  }

  return (
    <>
      {inFooter ? (
        <StyledMenuButtonWrapper disabled={disabled} onClick={() => setOpen(true)}>
          <StorageIcon />
          <div>{t('OfflineLibrary', 'On disk')}</div>
        </StyledMenuButtonWrapper>
      ) : (
        <ListItem button disabled={disabled} onClick={() => setOpen(true)}>
          <ListItemIcon>
            <StorageIcon />
          </ListItemIcon>
          <ListItemText primary={t('OfflineLibrary', 'On disk')} />
        </ListItem>
      )}
      <Dialog open={open} onClose={() => setOpen(false)} fullWidth maxWidth='md'>
        <DialogTitle>{t('OfflineLibrary', 'On disk')}</DialogTitle>
        <DialogContent>
          {isLoading && <Typography>{t('OfflineLoading', 'Loading…')}</Typography>}
          {isError && <Typography role='alert'>{t('OfflineLibraryError', 'Could not load offline files')}</Typography>}
          {!isLoading && !isError && !groups.size && (
            <Typography>{t('OfflineLibraryEmpty', 'No saved files')}</Typography>
          )}
          {error && <Typography role='alert'>{error}</Typography>}
          {Array.from(groups, ([hash, files]) => (
            <section key={hash} style={{ marginBottom: 16 }}>
              <Typography variant='h6'>{files[0].title}</Typography>
              {files[0].whole && (
                <Button onClick={() => setDeleting(files[0])}>{t('OfflineRemove', 'Delete from disk')}</Button>
              )}
              {files.map(file => (
                <div key={file.index} style={{ display: 'flex', flexWrap: 'wrap', alignItems: 'center', gap: 8 }}>
                  <span>
                    {file.path.split(/[\\/]/).pop()} · {humanizeSize(file.size)}
                    {file.viewed ? ` · ${t('Viewed')}` : ''}
                  </span>
                  <Button
                    component='a'
                    href={`${streamHost()}?link=${hash}&index=${file.index}&play`}
                    target='_blank'
                    rel='noreferrer'
                    size='small'
                  >
                    {t('Play', 'Play')}
                  </Button>
                  {!file.whole && (
                    <Button onClick={() => setDeleting(file)} size='small'>
                      {t('OfflineRemove', 'Delete from disk')}
                    </Button>
                  )}
                </div>
              ))}
            </section>
          ))}
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setOpen(false)}>{t('Close')}</Button>
        </DialogActions>
      </Dialog>
      <Dialog open={!!deleting} onClose={() => !busy && setDeleting(null)}>
        <DialogTitle>{deleting?.whole ? t('OfflineRemoveConfirm') : t('OfflineFileRemoveConfirm')}</DialogTitle>
        <DialogActions>
          <Button disabled={busy} onClick={() => setDeleting(null)}>
            {t('Cancel')}
          </Button>
          <Button disabled={busy} onClick={remove}>
            {t('OfflineRemove', 'Delete from disk')}
          </Button>
        </DialogActions>
      </Dialog>
    </>
  )
}
