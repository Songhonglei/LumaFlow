// Shared by the Studio classic scripts and the stand-alone approval page.
function formatTimestamp(value, part='both') {
  if (value == null || value === '' || String(value).startsWith('0001-')) return '';
  const pad=n=>String(n).padStart(2,'0');
  // Plain calendar values have no timezone.
  if (/^\d{4}-\d{2}-\d{2}$/.test(value)) return value.replaceAll('-','/');
  const d=new Date(value);
  if (!Number.isFinite(d.getTime()) || d.getFullYear()<1970) return '';
  const day=[d.getFullYear(),pad(d.getMonth()+1),pad(d.getDate())].join('/');
  const clock=[d.getHours(),d.getMinutes(),d.getSeconds()].map(pad).join(':');
  return part==='date' ? day : part==='time' ? clock : day+' '+clock;
}
