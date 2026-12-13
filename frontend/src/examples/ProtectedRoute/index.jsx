import { Navigate } from "react-router";

const ProtectedRoute = ({ isAuthenticated, redirectPath = "/auth/login", children }) => {

  if (!isAuthenticated) {
    return <Navigate to={redirectPath} replace />;
  }

  return children;
};

export default ProtectedRoute;
