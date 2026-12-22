#pragma once

// Reload the existing minimap table; storage remains in the established globals.
void SetMinimapPos();

class SText;
void PositionInstanceCount(SText& count);

class SListBox;
bool AddFlightRow(SListBox& list, int x, int y, const char* destination);
