import { describe, expect, it, vi } from 'vitest'
import { screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { LoginPage, RegisterPage } from './AuthPages'
import { apiError, makeAuth, renderWithProviders } from '../test/utils'

const dashboard = { path: '/dashboard', element: <p>Dashboard home</p> }

describe('LoginPage', () => {
  it('validates required fields before calling the API', async () => {
    const auth = makeAuth({ status: 'anonymous', user: null })
    renderWithProviders(<LoginPage />, { route: '/login', path: '/login', auth })
    await userEvent.click(screen.getByRole('button', { name: 'Log in' }))
    expect(screen.getByText('Email is required')).toBeInTheDocument()
    expect(screen.getByText('Password is required')).toBeInTheDocument()
    expect(auth.login).not.toHaveBeenCalled()
    expect(screen.getByLabelText('Email')).toHaveAttribute('aria-invalid', 'true')
  })

  it('logs in and navigates to the dashboard', async () => {
    const auth = makeAuth({ status: 'anonymous', user: null })
    renderWithProviders(<LoginPage />, { route: '/login', path: '/login', auth, extraRoutes: [dashboard] })
    await userEvent.type(screen.getByLabelText('Email'), ' ada@example.com ')
    await userEvent.type(screen.getByLabelText('Password'), 'password123')
    await userEvent.click(screen.getByRole('button', { name: 'Log in' }))
    expect(auth.login).toHaveBeenCalledWith('ada@example.com', 'password123')
    expect(await screen.findByText('Dashboard home')).toBeInTheDocument()
  })

  it('shows the API error on invalid credentials', async () => {
    const auth = makeAuth({ status: 'anonymous', user: null, login: vi.fn().mockRejectedValue(apiError(401, 'invalid email or password')) })
    renderWithProviders(<LoginPage />, { route: '/login', path: '/login', auth })
    await userEvent.type(screen.getByLabelText('Email'), 'ada@example.com')
    await userEvent.type(screen.getByLabelText('Password'), 'wrongpass1')
    await userEvent.click(screen.getByRole('button', { name: 'Log in' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('Invalid email or password')
  })

  it('toggles password visibility', async () => {
    renderWithProviders(<LoginPage />, { auth: makeAuth({ status: 'anonymous', user: null }) })
    const pw = screen.getByLabelText('Password')
    expect(pw).toHaveAttribute('type', 'password')
    await userEvent.click(screen.getByRole('button', { name: 'Show password' }))
    expect(pw).toHaveAttribute('type', 'text')
  })
})

describe('RegisterPage', () => {
  it('enforces password rules on the client', async () => {
    const auth = makeAuth({ status: 'anonymous', user: null })
    renderWithProviders(<RegisterPage />, { auth })
    await userEvent.type(screen.getByLabelText('Name'), 'Ada')
    await userEvent.type(screen.getByLabelText('Email'), 'ada@example.com')
    await userEvent.type(screen.getByLabelText('Password'), 'onlyletters')
    await userEvent.click(screen.getByRole('button', { name: 'Create account' }))
    expect(screen.getByText('Include at least one letter and one number')).toBeInTheDocument()
    expect(auth.register).not.toHaveBeenCalled()
  })

  it('maps server field errors onto inputs', async () => {
    const auth = makeAuth({
      status: 'anonymous',
      user: null,
      register: vi.fn().mockRejectedValue(apiError(422, 'please correct the highlighted fields', { email: 'enter a valid email address' })),
    })
    renderWithProviders(<RegisterPage />, { auth })
    await userEvent.type(screen.getByLabelText('Name'), 'Ada')
    await userEvent.type(screen.getByLabelText('Email'), 'ada@example.com')
    await userEvent.type(screen.getByLabelText('Password'), 'password123')
    await userEvent.click(screen.getByRole('button', { name: 'Create account' }))
    expect(await screen.findByText('Enter a valid email address')).toBeInTheDocument()
  })

  it('registers and redirects', async () => {
    const auth = makeAuth({ status: 'anonymous', user: null })
    renderWithProviders(<RegisterPage />, { route: '/register', path: '/register', auth, extraRoutes: [dashboard] })
    await userEvent.type(screen.getByLabelText('Name'), '  Ada  ')
    await userEvent.type(screen.getByLabelText('Email'), 'ada@example.com')
    await userEvent.type(screen.getByLabelText('Password'), 'password123')
    expect(screen.getByText('Fair')).toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: 'Create account' }))
    expect(auth.register).toHaveBeenCalledWith({ name: 'Ada', email: 'ada@example.com', password: 'password123' })
    expect(await screen.findByText('Dashboard home')).toBeInTheDocument()
  })
})
