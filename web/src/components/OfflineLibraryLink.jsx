import { ListItem, ListItemIcon, ListItemText } from '@material-ui/core'
import StorageIcon from '@material-ui/icons/Storage'
import { useTranslation } from 'react-i18next'
import { StyledMenuButtonWrapper } from 'style/CustomMaterialUiStyles'

export default function OfflineLibraryLink({ disabled, selected, onClick, inFooter = false }) {
  const { t } = useTranslation()
  const label = t('OfflineLibrary', 'On disk')
  const current = selected ? 'page' : undefined

  if (inFooter) {
    return (
      <StyledMenuButtonWrapper disabled={disabled} selected={selected} aria-current={current} onClick={onClick}>
        <StorageIcon />
        <div>{label}</div>
      </StyledMenuButtonWrapper>
    )
  }

  return (
    <ListItem button disabled={disabled} selected={selected} aria-current={current} onClick={onClick}>
      <ListItemIcon>
        <StorageIcon />
      </ListItemIcon>
      <ListItemText primary={label} />
    </ListItem>
  )
}
