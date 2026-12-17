"""Shared treehouse layout (meters). The window wall faces the camera; x right, z up, y away from camera."""
WALL_Y = 0.25
SHELF_Z = -0.200                     # shelf top
WIN_X0, WIN_X1, WIN_Z0, WIN_Z1 = -0.46, 0.02, -0.20, 0.20   # window opening
# toy radio
R_CX, R_W, R_H, R_D = -0.210, 0.360, 0.240, 0.140
R_Y0 = -0.020                        # radio front face
R_Z0 = SHELF_Z
DIAL_CZ = R_Z0 + 0.172               # dial center height
PLATE_W, PLATE_H = 0.264, 0.066      # printed dial face (4:1)
U0, U1 = 0.10, 0.90                  # 88 and 108 on the plate
X88 = R_CX - PLATE_W / 2 + U0 * PLATE_W
X108 = R_CX - PLATE_W / 2 + U1 * PLATE_W
# chalkboard (station list), surface box
CB_X0, CB_X1, CB_Z0, CB_Z1 = 0.085, 0.460, -0.168, 0.128
CB_Y = 0.17
TEX_PPM = 4000
