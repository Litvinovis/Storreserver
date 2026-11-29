export const displayVersion = version => {
  const release = /^Storreserver\.(\d+)$/i.exec(String(version || '').trim())
  return release ? `v.${release[1]}` : version
}
