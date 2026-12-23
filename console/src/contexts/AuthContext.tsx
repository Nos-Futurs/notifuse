import { createContext, useContext, useState, useEffect, ReactNode, useCallback } from 'react'
import { authService } from '../services/api/auth'
import { workspaceService } from '../services/api/workspace'
import { createEmptyPermissions, createFullPermissions } from '../services/api/permissions'
import { Workspace, UserPermissions } from '../services/api/types'
import { isRootUser } from '../services/api/auth'

export interface User {
  id: string
  email: string
  language?: string
}

interface AuthContextType {
  user: User | null
  workspaces: Workspace[]
  isAuthenticated: boolean
  signin: (token: string) => Promise<void>
  signout: () => Promise<void>
  loading: boolean
  refreshWorkspaces: () => Promise<void>
}

// eslint-disable-next-line react-refresh/only-export-components -- Context co-located with provider
export const AuthContext = createContext<AuthContextType | undefined>(undefined)

export function AuthProvider({ children }: { children: ReactNode }) {
  const [user, setUser] = useState<User | null>(null)
  const [workspaces, setWorkspaces] = useState<Workspace[]>([])
  const [loading, setLoading] = useState(true)

  const checkAuth = useCallback(async () => {
    // console.log('checkAuth')
    try {
      // Check if a token exists in localStorage
      const token = localStorage.getItem('auth_token')
      if (!token) {
        setLoading(false)
        return
      }

      // Token exists, fetch current user data
      const { user, workspaces } = await authService.getCurrentUser()
      setUser(user)
      setWorkspaces(workspaces ?? [])
      setLoading(false)
    } catch {
      // If there's an error (like an expired token), clear the storage
      localStorage.removeItem('auth_token')
      setUser(null)
      setWorkspaces([])
      setLoading(false)
    }
  }, [])

  useEffect(() => {
    // Check for existing session on component mount
    void checkAuth()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  const signin = async (token: string) => {
    // console.log('signin')
    try {
      // Store token in localStorage for persistence
      localStorage.setItem('auth_token', token)

      // Fetch current user data using the token
      const { user, workspaces } = await authService.getCurrentUser()
      setUser(user)
      setWorkspaces(workspaces ?? [])
    } catch (error) {
      // If there's an error, clear the storage
      localStorage.removeItem('auth_token')
      throw error
    }
  }

  const signout = async () => {
    try {
      // Call backend to invalidate all sessions
      await authService.logout()
    } catch (error) {
      // Even if backend call fails, we still logout locally
      console.error('Failed to logout on backend:', error)
    }

    // Remove token from localStorage
    localStorage.removeItem('auth_token')

    // Clear user data
    setUser(null)
    setWorkspaces([])
  }

  const refreshWorkspaces = async () => {
    const { workspaces } = await authService.getCurrentUser()
    // getCurrentUser declares workspaces as Workspace[] | null; normalize before it reaches
    // state that consumers index and map over.
    setWorkspaces(workspaces ?? [])
  }

  // console.log('user', user)

  return (
    <AuthContext.Provider
      value={{
        user,
        workspaces,
        isAuthenticated: !!user,
        signin,
        signout,
        loading,
        refreshWorkspaces
      }}
    >
      {children}
    </AuthContext.Provider>
  )
}

// eslint-disable-next-line react-refresh/only-export-components -- Hook co-located with context
export function useAuth() {
  const context = useContext(AuthContext)
  if (context === undefined) {
    throw new Error('useAuth must be used within an AuthProvider')
  }
  return context
}

// Fallback permission sets used when there is no member record to read from: a root user (who
// has everything) and a non-member or failed lookup (who has nothing). Both are built from
// ALL_PERMISSION_RESOURCES, so a resource added to the type cannot end up silently absent here,
// which every permission gate reads as "denied".
const ROOT_USER_PERMISSIONS: UserPermissions = createFullPermissions()

const NO_PERMISSIONS: UserPermissions = createEmptyPermissions()

// Custom hook to get user permissions for a specific workspace
// eslint-disable-next-line react-refresh/only-export-components -- Hook co-located with context
export function useWorkspacePermissions(workspaceId: string) {
  const { user } = useAuth()
  const key = JSON.stringify([user?.id,user?.email,workspaceId])
  const [grant,store] = useState<{key:string;permissions:UserPermissions;owner:boolean}>()
  useEffect(()=>{
    if(!user || !workspaceId || isRootUser(user.email))return
    let active=true
    workspaceService.getMembers(workspaceId).then(response=>{
      if(!active)return
      const member=response.members.find(m=>m.user_id===user.id)
      const owner=member?.role==='owner'
      const permissions=owner ? createFullPermissions() : {...createEmptyPermissions(), ...member?.permissions}
      store({key,permissions,owner})
    }).catch(()=>{
      if(active)store({key,permissions:NO_PERMISSIONS,owner:false})
    })
    return ()=>{active=false}
  },[key,user,workspaceId])
  if(!user || !workspaceId)return {permissions:NO_PERMISSIONS,loading:false,isOwner:false}
  if(isRootUser(user.email))return {permissions:ROOT_USER_PERMISSIONS,loading:false,isOwner:true}
  if(grant?.key!==key)return {permissions:null,loading:true,isOwner:false}
  return {permissions:grant.permissions,loading:false,isOwner:grant.owner}
}
