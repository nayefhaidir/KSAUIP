import {beforeEach,describe,expect,it} from 'vitest';
import {fireEvent,render,screen} from '@testing-library/react';
import {QueryClient,QueryClientProvider} from '@tanstack/react-query';
import App from './App';

describe('login form',()=>{
 beforeEach(()=>{localStorage.clear();sessionStorage.clear()});
 it('requires username and password',async()=>{
  const client=new QueryClient({defaultOptions:{mutations:{retry:false}}});
  render(<QueryClientProvider client={client}><App/></QueryClientProvider>);
  fireEvent.click(screen.getByRole('button',{name:'Masuk'}));
  expect(await screen.findByText('Nama pengguna wajib diisi')).toBeInTheDocument();
  expect(screen.getByText('Kata sandi wajib diisi')).toBeInTheDocument();
 });
});
