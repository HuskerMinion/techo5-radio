"""Shared jukebox layout (meters). Front face at y = 0, x to the right, z up."""
HALF_W = 0.45          # cabinet half width
ZS, ZC = 0.050, 0.215  # arch springs / crown (outer)
HOOD = 0.034           # mahogany hood band thickness around the arch glass
PIL_X = 0.360          # pilaster inner edge (mahogany columns from here to the cabinet side)
TUBE_X, TUBE_R = 0.405, 0.017
# title-strip window and speaker grille (station list area)
WIN_X0, WIN_X1, WIN_Z0, WIN_Z1 = -0.335, -0.072, -0.245, 0.000
GR_X0, GR_X1, GR_Z0, GR_Z1 = -0.012, 0.335, -0.245, 0.000
COLS, ROWS = 2, 5
CARD_W, CARD_H = 0.119, 0.0405
ROW_PITCH = 0.0472
TEX_PPM = 4000  # rack texture pixels per meter


def card_centers():
    """(label, x, z) in reading order A1..A5, B1..B5 (column A first)."""
    w = WIN_X1 - WIN_X0
    cx = [WIN_X0 + w * 0.25 + 0.0005, WIN_X0 + w * 0.75 - 0.0005]
    h = WIN_Z1 - WIN_Z0
    top = WIN_Z1 - (h - ROWS * ROW_PITCH) / 2 - ROW_PITCH / 2
    out = []
    for c in range(COLS):
        for r in range(ROWS):
            out.append(("AB"[c] + str(r + 1), cx[c], top - r * ROW_PITCH))
    return out
