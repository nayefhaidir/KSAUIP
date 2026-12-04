export const apiBase = import.meta.env.VITE_API_BASE || '/api/v1';
export function token(){return sessionStorage.getItem('ksa-token')||''}
export async function api<T>(path:string,init:RequestInit={}):Promise<T>{
 const headers = new Headers(init.headers); headers.set('Accept','application/json');
 if(token())headers.set('Authorization',`Bearer ${token()}`);
 if(init.body && !(init.body instanceof FormData))headers.set('Content-Type','application/json');
 const res=await fetch(`${apiBase}${path}`,{...init,headers});
 const payload=await res.json().catch(()=>null);
 if(!res.ok){
  if(res.status===401&&path!=='/auth/login'&&typeof window!=='undefined')window.dispatchEvent(new Event('ksa:unauthorized'));
  throw new Error(payload?.error||`Permintaan gagal (${res.status}).`);
 }
 return payload as T;
}
