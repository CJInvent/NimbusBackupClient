export async function remove(t) {
  if (!window.confirm(t('confirmDeleteServer'))) return false
  return true
}
