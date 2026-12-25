using System.Windows.Media;
namespace PaleticaStudio.Core;

public static class PreviewGeometry
{
    public static List<(int Colour,Geometry Geometry)> Groups(Draft draft)
    {
        // One fill per colour cancels internal brush-direction boundaries.
        // SVG contours remain unchanged in the exported drawing.
        var result=new List<(int,Geometry)>();
        for(int c=0;c<draft.Palette.Count;c++)
        {
            var group=new GeometryGroup{FillRule=FillRule.Nonzero};foreach(var r in draft.Regions.Where(r=>r.Colour==c))group.Children.Add(r.Geometry!);group.Freeze();result.Add((c,group));
        }
        return result;
    }
    public static List<Geometry> Outlines(Draft draft)
    {
        // Resolve the filled union before stroking: brush seams are not object contours.
        return Groups(draft).Select(g=>
        {
            Geometry outline=g.Geometry.GetOutlinedPathGeometry(.01,ToleranceType.Absolute);
            outline.Freeze();return outline;
        }).ToList();
    }

}
